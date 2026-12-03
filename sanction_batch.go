package lunixi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"iter"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Bulk screening (/api/v1/sanction/batches): screen a whole customer file or
// many API rows as one job and download signed reports. Writes need
// sanction:batch_screen and an actorID, sent as X-Actor-Id (the person in
// your organization acting; required with an API key). Reads need
// sanction:batch_view. Heavy writes may answer 503
// sanction.batch.capacity_busy with Retry-After. Requests are maps checked
// against SanctionRoutes like the screening calls.

var (
	sanctionBatchMinor       = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
	sanctionBatchFileTypes   = map[string]string{".csv": "text/csv", ".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"}
	sanctionBatchReportTypes = []string{SanctionBatchReportPDF, SanctionBatchReportPDFTr, SanctionBatchReportPDFEn, SanctionBatchReportXLSX, SanctionBatchReportCSV}
)

// ListCatalog lists the lists a bulk screening job can cover: {lists}.
// Filter: riskDomain.
func (s *SanctionClient) ListCatalog(ctx context.Context, filters map[string]any) (json.RawMessage, error) {
	return s.data(ctx, "listCatalog", nil, filters)
}

// CreateBatch opens a job (DRAFT): name, retentionDays (1–90, default 30),
// defaultSubjectType, listScope ({riskDomain} or {listIds, excludeListIds}),
// headlineGroups. idempotencyKey makes a retry return the same job; when it
// is empty a random key is sent, so the SDK's own retries cannot open a
// second job. Returns {batch}.
func (s *SanctionClient) CreateBatch(ctx context.Context, request map[string]any, actorID, idempotencyKey string) (json.RawMessage, error) {
	if idempotencyKey == "" {
		idempotencyKey = "sanction-batch-" + randomUUID()
	}
	return s.batchData(ctx, "createBatch", nil, request, actorID, idempotencyKey)
}

// AppendBatchRows adds API rows to a DRAFT job: chunkNo (0–99) and rows (at
// most 5000: name, subjectType, dateOfBirth, country, identifiers,
// customerReference). The same chunk with the same rows changes nothing.
// Returns {accepted, rowCount}.
func (s *SanctionClient) AppendBatchRows(ctx context.Context, batchID string, request map[string]any, actorID string) (json.RawMessage, error) {
	return s.batchData(ctx, "appendBatchRows", map[string]string{"batchId": batchID}, request, actorID, "")
}

// CreateBatchUploadSession declares a .csv / .xlsx file (fileName,
// contentType, bytes, sha256) and returns {uploadId, partSize, expiresAt,
// parts}. UploadBatchFile runs the whole upload.
func (s *SanctionClient) CreateBatchUploadSession(ctx context.Context, batchID string, request map[string]any, actorID string) (json.RawMessage, error) {
	return s.batchData(ctx, "createBatchUploadSession", map[string]string{"batchId": batchID}, request, actorID, "")
}

// CompleteBatchUpload closes the upload: uploadId and parts [{partNo, etag}].
// Returns {batch, columns, suggestedMapping, unmappedColumns, warnings}.
func (s *SanctionClient) CompleteBatchUpload(ctx context.Context, batchID string, request map[string]any, actorID string) (json.RawMessage, error) {
	return s.batchData(ctx, "completeBatchUpload", map[string]string{"batchId": batchID}, request, actorID, "")
}

// UploadBatchFile uploads a .csv or .xlsx file in one call: its sha256, the
// upload session, a PUT of every part to its signed URL and the completion.
// The PUTs go straight to the storage host with only the body and its
// Content-Length, never the access token or the signature. A failed PUT is
// not retried and the upload is not completed; call UploadBatchFile again (a
// new session replaces the open one). Returns what CompleteBatchUpload
// returns.
func (s *SanctionClient) UploadBatchFile(ctx context.Context, batchID, path, actorID string) (json.RawMessage, error) {
	if !actorIDPattern.MatchString(strings.TrimSpace(actorID)) {
		return nil, invalid("actorID (X-Actor-Id) is required: the person in your organization acting, 1–64 characters of letters, digits and . _ @ + -")
	}
	fileName := filepath.Base(path)
	contentType, ok := sanctionBatchFileTypes[strings.ToLower(filepath.Ext(fileName))]
	if !ok {
		return nil, invalid("the batch file must end in .csv or .xlsx")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, invalid("the batch file cannot be read")
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil || size == 0 {
		return nil, invalid("the batch file is empty or cannot be read")
	}
	raw, err := s.CreateBatchUploadSession(ctx, batchID, map[string]any{
		"fileName": fileName, "contentType": contentType, "bytes": size, "sha256": hex.EncodeToString(hash.Sum(nil)),
	}, actorID)
	if err != nil {
		return nil, err
	}
	var session struct {
		UploadID string `json:"uploadId"`
		Parts    []struct {
			PartNo int64  `json:"partNo"`
			URL    string `json:"url"`
			Bytes  int64  `json:"bytes"`
		} `json:"parts"`
	}
	if json.Unmarshal(raw, &session) != nil || session.UploadID == "" || len(session.Parts) == 0 {
		return nil, &APIError{Code: "BATCH_UPLOAD_SESSION_UNUSABLE"}
	}
	var total int64
	for i, part := range session.Parts {
		if part.PartNo != int64(i+1) || part.Bytes < 1 || !(strings.HasPrefix(part.URL, "https://") || strings.HasPrefix(part.URL, "http://")) {
			return nil, &APIError{Code: "BATCH_UPLOAD_SESSION_UNUSABLE"}
		}
		total += part.Bytes
	}
	if total != size {
		return nil, &APIError{Code: "BATCH_UPLOAD_SESSION_UNUSABLE"}
	}
	parts := make([]any, 0, len(session.Parts))
	var offset int64
	for _, part := range session.Parts {
		body := make([]byte, part.Bytes)
		if _, err = file.ReadAt(body, offset); err != nil {
			return nil, invalid("the batch file became shorter while it was being uploaded")
		}
		etag, err := s.client.putBatchPart(ctx, part.URL, body)
		if err != nil {
			return nil, err
		}
		parts = append(parts, map[string]any{"partNo": part.PartNo, "etag": etag})
		offset += part.Bytes
	}
	return s.CompleteBatchUpload(ctx, batchID, map[string]any{"uploadId": session.UploadID, "parts": parts}, actorID)
}

// SetBatchColumnMapping confirms which file column is which field: mapping
// {column header: field} (name required; subjectType, dateOfBirth, country,
// tckn, vkn, passport, customerReference, at most four identifier:<type>)
// and defaultSubjectType. Returns {batch} (VALIDATING).
func (s *SanctionClient) SetBatchColumnMapping(ctx context.Context, batchID string, request map[string]any, actorID string) (json.RawMessage, error) {
	return s.batchData(ctx, "setBatchColumnMapping", map[string]string{"batchId": batchID}, request, actorID, "")
}

// GetBatchValidation reads the validation summary: {status, counts,
// invalidByReason, samples}.
func (s *SanctionClient) GetBatchValidation(ctx context.Context, batchID string) (json.RawMessage, error) {
	return s.data(ctx, "getBatchValidation", map[string]string{"batchId": batchID}, nil)
}

// GetBatchEstimate reads what the job will cost: {estimateRows,
// estimateAmountMinor, unitFeeMinor, currency, pricingSource}.
func (s *SanctionClient) GetBatchEstimate(ctx context.Context, batchID string) (json.RawMessage, error) {
	return s.data(ctx, "getBatchEstimate", map[string]string{"batchId": batchID}, nil)
}

// SubmitBatch queues the job, confirming the estimateAmountMinor of
// GetBatchEstimate (409 sanction.batch.estimate_mismatch when it changed).
// Returns {batch} (QUEUED).
func (s *SanctionClient) SubmitBatch(ctx context.Context, batchID, estimateAmountMinor, actorID string) (json.RawMessage, error) {
	if !sanctionBatchMinor.MatchString(estimateAmountMinor) {
		return nil, invalid("estimateAmountMinor must be the estimate's integer string in minor units")
	}
	body := map[string]any{"confirmEstimate": true, "estimateAmountMinor": estimateAmountMinor}
	return s.batchData(ctx, "submitBatch", map[string]string{"batchId": batchID}, body, actorID, "")
}

// CancelBatch cancels the job: reason (optional). Rows screened before the
// cancellation stay billed. Returns {batch, note}.
func (s *SanctionClient) CancelBatch(ctx context.Context, batchID string, request map[string]any, actorID string) (json.RawMessage, error) {
	return s.batchData(ctx, "cancelBatch", map[string]string{"batchId": batchID}, request, actorID, "")
}

// ListBatches lists your jobs, newest first. Filters: limit, cursor, status
// (one or a list).
func (s *SanctionClient) ListBatches(ctx context.Context, filters map[string]any) (*CursorPage, error) {
	return s.page(ctx, "listBatches", nil, filters)
}

// IterateBatches yields every job, page by page.
func (s *SanctionClient) IterateBatches(ctx context.Context, filters map[string]any) iter.Seq2[json.RawMessage, error] {
	return iterateCursor(ctx, filters, s.ListBatches)
}

// GetBatch reads one job: {batch}.
func (s *SanctionClient) GetBatch(ctx context.Context, batchID string) (json.RawMessage, error) {
	return s.data(ctx, "getBatch", map[string]string{"batchId": batchID}, nil)
}

// ListBatchResults lists result rows without their hits. Filters: limit,
// cursor, decision, tier, group, listId, basis (LINKED), customerReference,
// status (decision and status: one or a list).
func (s *SanctionClient) ListBatchResults(ctx context.Context, batchID string, filters map[string]any) (*CursorPage, error) {
	return s.page(ctx, "listBatchResults", map[string]string{"batchId": batchID}, filters)
}

// IterateBatchResults yields every result row, page by page.
func (s *SanctionClient) IterateBatchResults(ctx context.Context, batchID string, filters map[string]any) iter.Seq2[json.RawMessage, error] {
	return iterateCursor(ctx, filters, func(ctx context.Context, page map[string]any) (*CursorPage, error) {
		return s.ListBatchResults(ctx, batchID, page)
	})
}

// GetBatchResultRow reads one result row with its hits: {row}. rowNo starts
// at 1.
func (s *SanctionClient) GetBatchResultRow(ctx context.Context, batchID string, rowNo int) (json.RawMessage, error) {
	if rowNo < 1 {
		return nil, invalid("rowNo must be a positive integer")
	}
	return s.data(ctx, "getBatchResultRow", map[string]string{"batchId": batchID, "rowNo": strconv.Itoa(rowNo)}, nil)
}

// GetBatchReportUrl returns a signed download URL for a report (300
// seconds): {url, expiresAt, sha256, bytes, fileName}. format is one of the
// SanctionBatchReport constants; lang ("tr", "en" or empty) picks the
// language of pdf.
func (s *SanctionClient) GetBatchReportUrl(ctx context.Context, batchID, format, lang string) (json.RawMessage, error) {
	known := false
	for _, value := range sanctionBatchReportTypes {
		known = known || value == format
	}
	if !known {
		return nil, invalid("format must be one of " + strings.Join(sanctionBatchReportTypes, ", "))
	}
	if lang != "" && lang != "tr" && lang != "en" {
		return nil, invalid("lang must be tr or en")
	}
	return s.data(ctx, "getBatchReportUrl", map[string]string{"batchId": batchID, "format": format}, map[string]any{"lang": lang})
}

// EraseBatch erases the job's rows, results and reports now: reason
// (optional). Returns {certificate}.
func (s *SanctionClient) EraseBatch(ctx context.Context, batchID string, request map[string]any, actorID string) (json.RawMessage, error) {
	return s.batchData(ctx, "eraseBatch", map[string]string{"batchId": batchID}, request, actorID, "")
}

// GetBatchErasureCertificate reads the erasure certificate of an erased job:
// {certificate} (with pdfUrl).
func (s *SanctionClient) GetBatchErasureCertificate(ctx context.Context, batchID string) (json.RawMessage, error) {
	return s.data(ctx, "getBatchErasureCertificate", map[string]string{"batchId": batchID}, nil)
}

func (s *SanctionClient) batchData(ctx context.Context, name string, params map[string]string, body map[string]any, actorID, idempotencyKey string) (json.RawMessage, error) {
	r, err := s.callAs(ctx, name, params, nil, body, actorID, idempotencyKey)
	if err != nil {
		return nil, err
	}
	return r.Data, nil
}

// putBatchPart sends one part to its signed storage URL. It deliberately
// bypasses exchange: no Authorization, X-Key-Id, X-Date, X-Nonce,
// X-Signature or Digest header, only the body and its Content-Length.
// Returns the part's ETag, verbatim.
func (c *Client) putBatchPart(ctx context.Context, url string, body []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		return "", invalid("batch upload URL")
	}
	req.ContentLength = int64(len(body))
	response, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", &APIError{Code: "STORAGE_TRANSPORT_ERROR"}
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(response.Body, storageErrorBodyLimit))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		code := "STORAGE_UPLOAD_FAILED"
		if match := storageErrorCodePattern.FindSubmatch(raw); match != nil {
			code = string(match[1])
		}
		return "", &APIError{StatusCode: response.StatusCode, Code: code}
	}
	etag := response.Header.Get("ETag")
	if etag == "" {
		return "", &APIError{StatusCode: response.StatusCode, Code: "STORAGE_ETAG_MISSING"}
	}
	return etag, nil
}
