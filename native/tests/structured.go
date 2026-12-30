package main

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"time"
)

type private string

func (private) LogValue() slog.Value { return slog.StringValue("hidden") }

func levels() {
	var l slog.Level
	fmt.Println(l.UnmarshalText([]byte("warn+2")), l.Level(), l.String())
	fmt.Println(l.AppendText([]byte("at:")))
	fmt.Println(l.MarshalText())
	raw, err := l.MarshalJSON()
	var back slog.Level
	fmt.Println(string(raw), err, back.UnmarshalJSON(raw), back == l, back.UnmarshalJSON([]byte(`"oops"`)) != nil)
	var v slog.LevelVar
	v.Set(l)
	fmt.Println(v.Level(), v.String())
	fmt.Println(v.AppendText(nil))
	fmt.Println(v.MarshalText())
	fmt.Println(v.UnmarshalText([]byte("DEBUG")), v.Level())
}

func values(t time.Time) {
	hidden := slog.AnyValue(private("value"))
	fmt.Println(hidden.Kind().String(), hidden.LogValuer().LogValue().String(), hidden.Resolve().Equal(slog.StringValue("hidden")))
	fmt.Println(slog.AnyValue(42).Any(), slog.IntValue(-2).Int64(), slog.Int64Value(-3).Int64(), slog.Uint64Value(1<<63).Uint64())
	fmt.Println(slog.BoolValue(true).Bool(), slog.Float64Value(1.25).Float64(), slog.TimeValue(t).Time(), slog.DurationValue(2*time.Second).Duration())
	a := slog.Group("a", "size", 2)
	b := slog.GroupAttrs("a", slog.Int("size", 2))
	fmt.Println(a.Equal(b), a.String(), slog.GroupValue(a, b).Group())
}

func main() {
	ctx := context.Background()
	t := time.Unix(123, 456).UTC()
	levels()
	values(t)
	r := slog.NewRecord(t, slog.LevelWarn, "test", 0)
	r.Add("msg2", "quoted text", slog.Any("private", private("sensitive")))
	r.AddAttrs(slog.Bool("ok", true), slog.Time("stamp", t), slog.Duration("delay", time.Millisecond), slog.Float64("n", 1.5), slog.Uint64("total", 1<<63), slog.Int64("offset", -8))
	copy := r.Clone()
	copy.AddAttrs(slog.String("extra", "only in clone"))
	fmt.Println(r.NumAttrs(), copy.NumAttrs(), copy.Source() == nil)
	copy.Attrs(func(a slog.Attr) bool { fmt.Print(a.Key, " "); return true })
	fmt.Println()
	var text, data bytes.Buffer
	// Remove wall clock timestamps supplied by the Logger. Keep the explicit
	// timestamp attribute so both handlers must encode it correctly.
	opts := &slog.HandlerOptions{Level: slog.LevelDebug, ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
		if len(groups) == 0 && a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}}
	h := slog.NewTextHandler(&text, opts)
	j := slog.NewJSONHandler(&data, opts)
	multi := slog.NewMultiHandler(h, j)
	fmt.Println(h.Enabled(ctx, -5), j.Enabled(ctx, -4), multi.Enabled(ctx, 0))
	fmt.Println(h.Handle(ctx, r), j.Handle(ctx, r), multi.Handle(ctx, copy))
	tags := []slog.Attr{slog.String("service", "worker")}
	for _, handler := range []slog.Handler{h.WithAttrs(tags), j.WithAttrs(tags), multi.WithAttrs(tags), h.WithGroup("job"), j.WithGroup("job"), multi.WithGroup("job")} {
		fmt.Println(handler.Handle(ctx, r))
	}
	l := slog.New(multi)
	fmt.Println(l.Enabled(ctx, 0), l.Handler() == multi)
	l = l.With("id", 3).WithGroup("details")
	l.Debug("D")
	l.DebugContext(ctx, "DC")
	l.Info("I")
	l.InfoContext(ctx, "IC")
	l.Warn("W")
	l.WarnContext(ctx, "WC")
	l.Error("E")
	l.ErrorContext(ctx, "EC")
	l.Log(ctx, 1, "custom")
	l.LogAttrs(ctx, 2, "attrs", slog.Int("id", 4))
	slog.SetDefault(slog.New(h))
	fmt.Println(slog.Default().Handler() == h, slog.SetLogLoggerLevel(slog.LevelWarn))
	slog.With("id", 5).Info("child")
	slog.Debug("D")
	slog.DebugContext(ctx, "DC")
	slog.Info("I")
	slog.InfoContext(ctx, "IC")
	slog.Warn("W")
	slog.WarnContext(ctx, "WC")
	slog.Error("E")
	slog.ErrorContext(ctx, "EC")
	slog.Log(ctx, 1, "custom")
	slog.LogAttrs(ctx, 2, "attrs", slog.Bool("ok", true))
	slog.NewLogLogger(j, slog.LevelWarn).Print("bridge")
	fmt.Print(text.String(), data.String())
}
