package excel

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"strings"
	"time"

	"github.com/tealeg/xlsx/v2"
	"github.com/treeyh/soc-go-common/core/consts"
	"github.com/treeyh/soc-go-common/core/logger"
)

const maxExcelDownloadBytes = 50 << 20 // 50MB

var excelHTTPClient = &http.Client{
	Timeout: 30 * time.Second,
}

func sanitizeExcelURL(rawURL string) string {
	u, err := neturl.Parse(rawURL)
	if err != nil {
		if idx := strings.Index(rawURL, "?"); idx >= 0 {
			return rawURL[:idx] + "?***"
		}
		return rawURL
	}
	if u.User != nil {
		if _, hasPass := u.User.Password(); hasPass {
			u.User = neturl.UserPassword(u.User.Username(), "***")
		}
	}
	if u.RawQuery != "" {
		u.RawQuery = "***"
	}
	return u.String()
}

func sanitizeExcelError(err error) error {
	if err == nil {
		return nil
	}
	var ue *neturl.Error
	if errors.As(err, &ue) && ue != nil && ue.URL != "" {
		copied := *ue
		copied.URL = sanitizeExcelURL(ue.URL)
		return &copied
	}
	return err
}

/**
* excelFileName 本地excel路径名
* orginFileUrl  远程excel url
* sheetIndex    第几份excel
* ignoreRows    忽略行数
* timeFormatIndex 需要转换时间格式的列
 */
func GenerateCSVFromXLSXFile(excelFileName string, orginFileUrl string, sheetIndex int, ignoreRows int, timeFormatIndex []int64) ([][]string, error) {
	var err error
	var xlFile *xlsx.File
	if orginFileUrl != "" {
		parsedURL, parseErr := neturl.Parse(orginFileUrl)
		if parseErr != nil {
			safeErr := sanitizeExcelError(parseErr)
			logger.Logger().Error(safeErr)
			return nil, safeErr
		}
		scheme := strings.ToLower(parsedURL.Scheme)
		if (scheme != "http" && scheme != "https") || parsedURL.Host == "" {
			schemeErr := fmt.Errorf("unsupported xlsx url scheme: %q", parsedURL.Scheme)
			logger.Logger().Error(schemeErr)
			return nil, schemeErr
		}

		resp, reqErr := excelHTTPClient.Get(orginFileUrl)
		if reqErr != nil {
			safeErr := sanitizeExcelError(reqErr)
			logger.Logger().Error(safeErr)
			return nil, safeErr
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			statusErr := fmt.Errorf("download xlsx failed with status %d", resp.StatusCode)
			logger.Logger().Error(statusErr)
			return nil, statusErr
		}

		data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxExcelDownloadBytes+1))
		if readErr != nil {
			logger.Logger().Error(readErr)
			return nil, readErr
		}
		if len(data) > maxExcelDownloadBytes {
			sizeErr := fmt.Errorf("xlsx file exceeds max allowed size of %d bytes", maxExcelDownloadBytes)
			logger.Logger().Error(sizeErr)
			return nil, sizeErr
		}

		xlFile, err = xlsx.OpenBinary(data)
	} else {
		xlFile, err = xlsx.OpenFile(excelFileName)
	}
	if err != nil {
		logger.Logger().Error(err)
		return nil, err
	}
	sheetLen := len(xlFile.Sheets)
	switch {
	case sheetLen == 0:
		return nil, errors.New("This XLSX file contains no sheets.")
	case sheetIndex < 0 || sheetIndex >= sheetLen:
		return nil, fmt.Errorf("No sheet %d available, please select a sheet between 0 and %d\n", sheetIndex, sheetLen-1)
	}
	sheet := xlFile.Sheets[sheetIndex]

	result, err := assemblyResult(sheet, xlFile.Date1904, ignoreRows, timeFormatIndex)
	if err != nil {
		return nil, err
	}

	return result, nil
}

func assemblyResult(sheet *xlsx.Sheet, date1904 bool, ignoreRows int, timeFormatIndex []int64) ([][]string, error) {

	result := [][]string{}
	for k, row := range sheet.Rows {
		if k < ignoreRows {
			continue
		}
		var vals []string
		if row != nil {
			for colIdx, cell := range row.Cells {
				str, err := cell.FormattedValue()
				if err != nil {
					return nil, err
				}
				if isInIndex(timeFormatIndex, int64(colIdx)) {
					t, err := cell.GetTime(date1904)
					if err != nil {
						logger.Logger().Error(err)
					} else {
						str = t.Format(consts.AppTimeFormat)
					}
				}
				vals = append(vals, str)
			}
		}
		result = append(result, vals)
	}
	return result, nil
}

func isInIndex(param []int64, index int64) bool {
	for _, v := range param {
		if v == index {
			return true
		}
	}
	return false
}
