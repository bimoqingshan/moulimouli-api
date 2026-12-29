package service

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestClientV1S3ClientSigV4PutGetRangeAndPresign(t *testing.T) {
	var (
		mu       sync.Mutex
		objects  = map[string][]byte{}
		lastAuth string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPut:
			lastAuth = r.Header.Get("Authorization")
			require.True(t, strings.HasPrefix(lastAuth, "AWS4-HMAC-SHA256 Credential=test-ak/"))
			require.NotEmpty(t, r.Header.Get("x-amz-date"))
			require.NotEmpty(t, r.Header.Get("x-amz-content-sha256"))
			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			objects[r.URL.Path] = body
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			data, ok := objects[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			http.ServeContent(w, r, "obj.bin", time.Unix(0, 0), bytes.NewReader(data))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	client := NewClientV1S3Client(ClientV1S3Config{
		Endpoint:       srv.URL,
		Bucket:         "moulimouli-test",
		AccessKey:      "test-ak",
		SecretKey:      "test-sk",
		Region:         "cn-nb2",
		ForcePathStyle: true,
		KeyPrefix:      "cloud-assets",
	})
	key := client.BuildObjectKey(42, "casset_abc", ".pptx")
	require.Equal(t, "cloud-assets/42/casset_abc.pptx", key)

	payload := []byte("0123456789ABCDEF")
	require.NoError(t, client.PutObject(context.Background(), key, "application/vnd.openxmlformats-officedocument.presentationml.presentation", payload))

	resp, err := client.GetObject(context.Background(), key, "bytes=2-7")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusPartialContent, resp.StatusCode)
	partial, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, "234567", string(partial))

	presigned, err := client.PresignGetURL(key, 15*time.Minute)
	require.NoError(t, err)
	require.Contains(t, presigned, "X-Amz-Algorithm=AWS4-HMAC-SHA256")
	require.Contains(t, presigned, "X-Amz-Credential=test-ak")
	require.Contains(t, presigned, "X-Amz-Signature=")
	require.Contains(t, presigned, "/moulimouli-test/cloud-assets/42/casset_abc.pptx")
}

func assertZipContains(t *testing.T, data []byte, expectedEntry string) {
	t.Helper()
	require.True(t, len(data) > 4 && data[0] == 'P' && data[1] == 'K', "expected ZIP header")
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	for _, f := range zr.File {
		if f.Name == expectedEntry {
			return
		}
	}
	t.Fatalf("ZIP archive missing expected entry %q", expectedEntry)
}

func TestClientV1DocumentSandboxPPTXDOCXXLSXPDF(t *testing.T) {
	ctx := context.Background()

	// 1. PPTX with multiple layouts (metrics, table, columns, bullets)
	pptxOut, err := ExecuteClientV1DocumentSandbox(ctx, ClientV1DocumentRequest{
		Kind:  "pptx",
		Title: "MouliMouli 2027 规划",
		Spec: map[string]any{
			"subtitle": "移动端多模态办公演示",
			"theme":    "midnight",
			"slides": []map[string]any{
				{
					"title": "核心指标",
					"metrics": []map[string]any{
						{"label": "日活", "value": "120K", "note": "+35%"},
						{"label": "留存", "value": "68%", "note": "次月"},
					},
				},
				{
					"title": "季度对比",
					"table": map[string]any{
						"headers": []string{"季度", "营收", "增速"},
						"rows":    [][]string{{"Q1", "100万", "20%"}, {"Q2", "150万", "50%"}},
					},
				},
				{
					"title":        "双栏对比",
					"left_column":  []string{"云端沙箱", "免安装"},
					"right_column": []string{"桌面协同", "本地项目"},
					"notes":        "强调双引擎无缝接力",
				},
			},
		},
	})
	require.NoError(t, err)
	require.Equal(t, 4, pptxOut.PageCount)
	require.Contains(t, pptxOut.PreviewHTML, "MouliMouli 2027 规划")
	assertZipContains(t, pptxOut.Data, "ppt/presentation.xml")

	// 2. DOCX
	docxOut, err := ExecuteClientV1DocumentSandbox(ctx, ClientV1DocumentRequest{
		Kind:  "docx",
		Title: "项目方案书",
		Spec: map[string]any{
			"subtitle": "Phase 2 交付说明",
			"sections": []map[string]any{
				{
					"heading":    "背景与目标",
					"paragraphs": []string{"打通手机端真文档生成能力。"},
					"bullets":    []string{"支持 PPTX", "支持 DOCX", "支持 XLSX", "支持 PDF"},
					"table": map[string]any{
						"headers": []string{"模块", "状态"},
						"rows":    [][]string{{"S3 存储", "完成"}, {"沙箱引擎", "完成"}},
					},
				},
			},
		},
	})
	require.NoError(t, err)
	require.Contains(t, docxOut.PreviewHTML, "项目方案书")
	assertZipContains(t, docxOut.Data, "word/document.xml")

	// 3. XLSX
	xlsxOut, err := ExecuteClientV1DocumentSandbox(ctx, ClientV1DocumentRequest{
		Kind:  "xlsx",
		Title: "预算表",
		Spec: map[string]any{
			"sheets": []map[string]any{
				{
					"name":        "Q1预算",
					"headers":     []string{"科目", "金额"},
					"rows":        [][]any{{"研发", 50000}, {"推广", 20000}},
					"summary_row": []any{"合计", "=SUM(B2:B3)"},
				},
			},
		},
	})
	require.NoError(t, err)
	require.Contains(t, xlsxOut.PreviewHTML, "Q1预算")
	assertZipContains(t, xlsxOut.Data, "xl/workbook.xml")

	// 4. PDF
	pdfOut, err := ExecuteClientV1DocumentSandbox(ctx, ClientV1DocumentRequest{
		Kind:  "pdf",
		Title: "月度报告",
		Spec: map[string]any{
			"subtitle": "2026年12月",
			"sections": []map[string]any{
				{
					"heading":    "摘要",
					"paragraphs": []string{"一切按计划推进，核心功能已上线。"},
					"bullets":    []string{"云端存储接入雨云 ROS", "真文档沙箱验证通过"},
				},
			},
		},
	})
	require.NoError(t, err)
	require.GreaterOrEqual(t, pdfOut.PageCount, 1)
	require.True(t, strings.HasPrefix(string(pdfOut.Data), "%PDF-"), "expected valid PDF header")
}
