package charts

import (
	"encoding/json"

	"github.com/go-echarts/go-echarts/v2/charts"
	"github.com/go-echarts/go-echarts/v2/opts"
)

// ReadingSeries is one named series of the reading chart, one value per label.
type ReadingSeries struct {
	Name   string
	Values []int64
}

// ReadingBar charts books read as bars on the left axis and pages read as a
// line on the right one, over the time axis: short labels on the axis, full
// titles in the hover tooltip.
func ReadingBar(labels, titles []string, books, pages ReadingSeries) *charts.Bar {
	bar := charts.NewBar()
	bar.SetGlobalOptions(
		charts.WithInitializationOpts(opts.Initialization{Width: "100%", Height: "360px", BackgroundColor: "transparent"}),
		charts.WithGridOpts(opts.Grid{Left: "8", Right: "8", Top: "40", Bottom: "0", ContainLabel: opts.Bool(true)}),
		charts.WithTooltipOpts(opts.Tooltip{Show: opts.Bool(true), Trigger: "axis"}),
		charts.WithLegendOpts(opts.Legend{Show: opts.Bool(true), TextStyle: &opts.TextStyle{Color: textColor}}),
		charts.WithXAxisOpts(opts.XAxis{
			AxisLabel: &opts.AxisLabel{Color: textColor},
		}),
		charts.WithYAxisOpts(opts.YAxis{
			Name:        books.Name,
			MinInterval: 1, // whole books
			AxisLabel:   &opts.AxisLabel{Color: textColor},
			SplitLine:   &opts.SplitLine{Show: opts.Bool(false)},
		}),
	)
	bar.ExtendYAxis(opts.YAxis{
		Name:        pages.Name,
		MinInterval: 1,
		AxisLabel:   &opts.AxisLabel{Color: textColor},
		SplitLine:   &opts.SplitLine{Show: opts.Bool(false)},
	})

	bar.SetXAxis(titles).AddSeries(books.Name, barData(books.Values))

	line := charts.NewLine()
	line.SetXAxis(titles).AddSeries(pages.Name, lineData(pages.Values),
		charts.WithLineChartOpts(opts.LineChart{YAxisIndex: 1, Smooth: opts.Bool(false)}),
	)
	bar.Overlap(line)

	// The categories are the full titles, which the axis tooltip shows; the
	// axis itself shows the short label of each category instead.
	short, _ := json.Marshal(labels)
	// go-echarts' YAxis has no nameTextStyle option; color the axis names directly.
	bar.AddJSFuncs(`%MY_ECHARTS%.setOption({xAxis: {axisLabel: {formatter: function(v, i) { return ` + string(short) + `[i]; }}}, yAxis: [{nameTextStyle: {color: "` + textColor + `"}}, {nameTextStyle: {color: "` + textColor + `"}}]});`)
	return bar
}

func barData(values []int64) []opts.BarData {
	out := make([]opts.BarData, len(values))
	for i, v := range values {
		out[i] = opts.BarData{Value: v}
	}
	return out
}

func lineData(values []int64) []opts.LineData {
	out := make([]opts.LineData, len(values))
	for i, v := range values {
		out[i] = opts.LineData{Value: v}
	}
	return out
}
