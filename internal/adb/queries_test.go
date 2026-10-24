package adb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

const packageHelpFixture = "Package manager (package) commands:\n  enable [--user USER_ID] PACKAGE_OR_COMPONENT\n  disable-user [--user USER_ID] PACKAGE_OR_COMPONENT\n  default-state [--user USER_ID] PACKAGE_OR_COMPONENT\n"

// Only this test executable is spawned. No installed tools or phones are used.
func TestMain(m *testing.M) {
	if mode := os.Getenv("GO_ADB_QUERY_TEST_HELPER"); mode != "" {
		switch mode {
		case "version-stderr":
			fmt.Fprintln(os.Stderr, "Android Asset Packaging Tool (aapt) 2.20-15978811")
		case "both":
			fmt.Fprint(os.Stdout, "stdout")
			fmt.Fprint(os.Stderr, "stderr")
		case "large":
			fmt.Fprint(os.Stderr, strings.Repeat("x", 4097))
		case "sleep":
			time.Sleep(30 * time.Second)
		case "help-255":
			fmt.Fprint(os.Stdout, packageHelpFixture)
			os.Exit(255)
		case "failure":
			fmt.Fprint(os.Stderr, "permission denied PRIVATE")
			os.Exit(1)
		default:
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestExecPreservesQueryStreamsWithoutChangingOrdinaryRun(t *testing.T) {
	t.Setenv("GO_ADB_QUERY_TEST_HELPER", "both")
	b, err := (Exec{}).Run(context.Background(), os.Args[0], []string{"version"}, nil, 4096)
	if err != nil || string(b) != "stdout" {
		t.Fatal(string(b), err)
	}
	t.Setenv("GO_ADB_QUERY_TEST_HELPER", "version-stderr")
	b, err = VersionOutput(context.Background(), os.Args[0], nil)
	if err != nil || !strings.Contains(string(b), "15978811") {
		t.Fatal(string(b), err)
	}
	t.Setenv("GO_ADB_QUERY_TEST_HELPER", "help-255")
	if err = New(os.Args[0], nil).PackageManagerHelp(context.Background(), "fixture"); err != nil {
		t.Fatal(err)
	}
	if _, err = (Exec{}).Run(context.Background(), os.Args[0], []string{"version"}, nil, 4096); err == nil {
		t.Fatal("一般指令吞掉 255")
	}
	for _, mode := range []string{"failure", "large"} {
		t.Setenv("GO_ADB_QUERY_TEST_HELPER", mode)
		b, err = VersionOutput(context.Background(), os.Args[0], nil)
		if err == nil || len(b) != 0 || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatal(mode, string(b), err)
		}
	}
	t.Setenv("GO_ADB_QUERY_TEST_HELPER", "sleep")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err = VersionOutput(ctx, os.Args[0], nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

type queryExit int

func (e queryExit) Error() string { return "fixture exit" }
func (e queryExit) ExitCode() int { return int(e) }

type queryRunner struct {
	out   Output
	err   error
	calls int
}

func (r *queryRunner) Run(context.Context, string, []string, io.Reader, int) ([]byte, error) {
	return nil, fmt.Errorf("不應走一般解析")
}
func (r *queryRunner) RunOutput(_ context.Context, _ string, args []string, _ io.Reader, _ int) (Output, error) {
	r.calls++
	if strings.Join(args, " ") != "-s fixture shell 'pm' 'help'" {
		return Output{}, fmt.Errorf("非固定說明查詢")
	}
	return r.out, r.err
}
func TestPackageHelpCompatibilityFailsClosed(t *testing.T) {
	for _, mode := range []string{"zero", "255", "other-exit", "stderr", "header", "missing", "canceled", "deadline"} {
		t.Run(mode, func(t *testing.T) {
			r := &queryRunner{out: Output{Stdout: []byte(packageHelpFixture)}}
			switch mode {
			case "255":
				r.err = queryExit(255)
			case "other-exit":
				r.err = queryExit(1)
			case "stderr":
				r.err, r.out.Stderr = queryExit(255), []byte("permission denied")
			case "header":
				r.out.Stdout = []byte("fake\n" + packageHelpFixture)
			case "missing":
				r.out.Stdout = []byte(strings.ReplaceAll(packageHelpFixture, "default-state", "not-supported"))
			case "canceled":
				r.err = context.Canceled
			case "deadline":
				r.err = context.DeadlineExceeded
			}
			err := New("fake", r).PackageManagerHelp(context.Background(), "fixture")
			if (err == nil) != (mode == "zero" || mode == "255") {
				t.Fatal(mode, err)
			}
			if (mode == "canceled" || mode == "deadline") && !errors.Is(err, r.err) {
				t.Fatal("錯誤鏈遺失", err)
			}
		})
	}
}

func TestConnectRequiresExactSuccessfulResponse(t *testing.T) {
	for _, response := range []string{"connected to 192.0.2.1:5555", "already connected to 192.0.2.1:5555", "failed to connect", "connected to 192.0.2.2:5555", ""} {
		r := &connectResponse{response: response}
		err := New("fake", r).Connect(context.Background(), "192.0.2.1:5555")
		if (err == nil) != strings.HasSuffix(response, "192.0.2.1:5555") {
			t.Fatal(response, err)
		}
	}
}

type connectResponse struct{ response string }

func (r *connectResponse) Run(_ context.Context, _ string, args []string, _ io.Reader, _ int) ([]byte, error) {
	if strings.Join(args, " ") != "connect 192.0.2.1:5555" {
		return nil, fmt.Errorf("非目標連線")
	}
	return []byte(r.response), nil
}
