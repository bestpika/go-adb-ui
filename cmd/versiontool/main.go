package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/bestpika/go-adb-ui/internal/buildinfo"
)

func run(args []string, out io.Writer, now time.Time) error {
	flags := flag.NewFlagSet("versiontool", flag.ContinueOnError)
	flags.SetOutput(out)
	root := flags.String("root", ".", "專案根目錄")
	check := flags.Bool("check", false, "只讀取及驗證，不升版")
	bump := flags.Bool("bump", false, "明確要求升版")
	confirm := flags.Bool("confirmed", false, "確認本次已獲升版授權")
	expected := flags.String("expected", "", "預期現有版號；首號使用 missing")
	missing := flags.Bool("allow-missing", false, "僅開發建置允許沒有版號")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *check == *bump {
		return fmt.Errorf("只能選擇 -check 或 -bump，不能帶其他參數")
	}
	var v string
	var err error
	if *check {
		if *confirm || *expected != "" {
			return fmt.Errorf("唯讀驗證不接受升版參數")
		}
		v, err = buildinfo.Check(*root, *missing)
	} else {
		if !*confirm || *expected == "" || *missing {
			return fmt.Errorf("升版須 -confirmed 及 -expected 現有版號；首次使用 missing")
		}
		previous := *expected
		if previous == "missing" {
			previous = ""
		}
		v, err = buildinfo.Bump(*root, previous, true, now)
	}
	if err != nil {
		return err
	}
	if v != "" {
		_, err = fmt.Fprintln(out, v)
	}
	return err
}
func main() {
	if err := run(os.Args[1:], os.Stdout, time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
