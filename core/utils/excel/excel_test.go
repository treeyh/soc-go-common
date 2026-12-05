package excel

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/tealeg/xlsx/v2"
	"github.com/treeyh/soc-go-common/core/utils/slice"
)

func TestGenerateCSVFromXLSXFile(t *testing.T) {
	t.Log(GenerateCSVFromXLSXFile("test.xlsx", "", 0, 0, []int64{1, 2}))
}

func TestGenerateCSVFromXLSXFile2(t *testing.T) {
	a := []int64{1, 2}
	fmt.Println(slice.Contain(a, 1))
}

func TestGenerateCSVFromXLSXFileSafety(t *testing.T) {
	// 1. 负数 sheetIndex 不应越界 panic
	assert.NotPanics(t, func() {
		rows, err := GenerateCSVFromXLSXFile("test.xlsx", "", -1, 0, nil)
		assert.Nil(t, rows)
		assert.Error(t, err)
	})

	// 2. 远程 HTTP 返回非 200 状态码应直接报错，而不是把 HTML/文本当作 zip 解析
	srv404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not found"))
	}))
	defer srv404.Close()

	rows, err := GenerateCSVFromXLSXFile("", srv404.URL+"/missing.xlsx", 0, 0, nil)
	assert.Nil(t, rows)
	if assert.Error(t, err) {
		assert.Contains(t, err.Error(), "404")
	}

	// 3. 远程正常返回有效 xlsx 可正确解析
	xlsxBytes, readErr := os.ReadFile("test.xlsx")
	assert.NoError(t, readErr)
	srvOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(xlsxBytes)
	}))
	defer srvOK.Close()

	rows, err = GenerateCSVFromXLSXFile("", srvOK.URL+"/test.xlsx", 0, 0, []int64{1, 2})
	assert.NoError(t, err)
	assert.NotEmpty(t, rows)

	// 4. Date1904 工作簿应按 1904 日期体系解析，不应偏移 4 年零 1 天
	f1904 := xlsx.NewFile()
	sheet, sErr := f1904.AddSheet("S1")
	assert.NoError(t, sErr)
	row := sheet.AddRow()
	cell := row.AddCell()
	expectedTime := time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)
	cell.SetDateTimeWithFormat(xlsx.TimeToExcelTime(expectedTime, true), "yyyy-mm-dd hh:mm:ss")

	var rawBuf bytes.Buffer
	assert.NoError(t, f1904.Write(&rawBuf))

	// tealeg/xlsx/v2 Save 默认写 date1904="false"，此处将 xl/workbook.xml 置为 date1904="true" 模拟真实 1904 工作簿
	zr, zErr := zip.NewReader(bytes.NewReader(rawBuf.Bytes()), int64(rawBuf.Len()))
	assert.NoError(t, zErr)
	path1904 := filepath.Join(t.TempDir(), "date1904.xlsx")
	outFile, cErr := os.Create(path1904)
	assert.NoError(t, cErr)
	zw := zip.NewWriter(outFile)
	for _, zf := range zr.File {
		rc, rErr := zf.Open()
		assert.NoError(t, rErr)
		data, rErr := io.ReadAll(rc)
		_ = rc.Close()
		assert.NoError(t, rErr)
		if zf.Name == "xl/workbook.xml" {
			data = []byte(strings.Replace(string(data), `date1904="false"`, `date1904="true"`, 1))
		}
		w, wErr := zw.Create(zf.Name)
		assert.NoError(t, wErr)
		_, wErr = w.Write(data)
		assert.NoError(t, wErr)
	}
	assert.NoError(t, zw.Close())
	assert.NoError(t, outFile.Close())

	rows1904, err := GenerateCSVFromXLSXFile(path1904, "", 0, 0, []int64{0})
	assert.NoError(t, err)
	if assert.Len(t, rows1904, 1) && assert.Len(t, rows1904[0], 1) {
		assert.Equal(t, "2024-06-01 12:00:00", rows1904[0][0])
	}

	// 5. ignoreRows == math.MinInt 不得发生整数下溢而跳过所有行
	rowsMinInt, err := GenerateCSVFromXLSXFile(path1904, "", 0, math.MinInt, []int64{0})
	assert.NoError(t, err)
	assert.Len(t, rowsMinInt, 1)

	// 6. 远程下载失败不应在错误中泄露预签名 URL 凭据，且非 http/https scheme 应被拒绝
	_, err = GenerateCSVFromXLSXFile("", "http://127.0.0.1:1/file.xlsx?Signature=oss_secret_sig&security-token=sts_tok", 0, 0, nil)
	if assert.Error(t, err) {
		assert.NotContains(t, err.Error(), "oss_secret_sig")
		assert.NotContains(t, err.Error(), "sts_tok")
	}
	_, err = GenerateCSVFromXLSXFile("", "file:///etc/passwd", 0, 0, nil)
	assert.Error(t, err)
}
