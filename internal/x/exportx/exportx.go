// Package exportx 是台账异步导出的通用助手：业务模块只需给出结果文件名、工作表名、表头，
// 以及一个「写数据行」的回调，即可用 pkg/excel 把结果流式写成 xlsx，并交给 core/job 的导出中心下载。
package exportx

import (
	"context"
	"io"

	"nextgrain--git/core/job"
	"nextgrain--git/pkg/excel"
)

// XlsxContentType 是 xlsx 的 content-type。
const XlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// Run 用 pkg/excel 建 Writer 与 Sheet（写出 header），调用 writeRows 写数据行，
// 再由 job.WriteResult 把 xlsx 流式写入结果文件并返回。writeRows 内可调用 report 汇报进度。
// report 由调用方在 writeRows 里使用，Run 透传即可，保持签名一致便于各模块复用。
func Run(ctx context.Context, j *job.Job, report job.Report, filename, sheet string, header []string, writeRows func(sh *excel.Sheet) error) (job.ResultFile, error) {
	return job.WriteResult(ctx, j, filename, XlsxContentType, func(w io.Writer) error {
		x := excel.NewWriter(w)
		sh, err := x.NewSheet(sheet, excel.SheetOptions{Header: header})
		if err != nil {
			return err
		}
		if err := writeRows(sh); err != nil {
			return err
		}
		return x.Close()
	})
}
