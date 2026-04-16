package output

import (
	"encoding/json"
	"fmt"
	"os"
)

type Printer struct{ Color bool }

func New(noColor bool) Printer {
	_, n := os.LookupEnv("NO_COLOR")
	return Printer{Color: !(noColor || n)}
}
func (p Printer) color(code, s string) string {
	if !p.Color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}
func (p Printer) Success(s string) { fmt.Println(p.color("32", s)) }
func (p Printer) Error(s string)   { fmt.Println(p.color("31", s)) }
func (p Printer) Info(s string)    { fmt.Println(p.color("36", s)) }
func (p Printer) Warn(s string)    { fmt.Println(p.color("33", s)) }
func PrintJSON(v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}
