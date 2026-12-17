// Unless explicitly stated otherwise all files in this repository are licensed
// under the MIT License.
// This product includes software developed at Datadog (https://www.datadoghq.com/).
// Copyright 2023-present Datadog, Inc.

package sqllexer

import (
	"strings"
	"testing"
	"unsafe"
)

// BackingArrayTestResult holds the output from a SQL processing function
// for backing array verification tests.
type BackingArrayTestResult struct {
	SQL      string
	Metadata *StatementMetadata
}

// BackingArrayTestFunc is the signature for SQL processing functions under test.
type BackingArrayTestFunc func(input string) (BackingArrayTestResult, error)

// stringSharesMemory checks if str's backing array overlaps with source's memory range.
// This uses unsafe to inspect the string header pointers.
func stringSharesMemory(str, source string) bool {
	if len(str) == 0 || len(source) == 0 {
		return false
	}
	strPtr := uintptr((*[2]uintptr)(unsafe.Pointer(&str))[0])
	srcPtr := uintptr((*[2]uintptr)(unsafe.Pointer(&source))[0])
	srcEnd := srcPtr + uintptr(len(source))
	return strPtr >= srcPtr && strPtr < srcEnd
}

// BackingArrayTestCase defines a test case for backing array verification.
type BackingArrayTestCase struct {
	Name         string
	Input        string
	MinInputSize int // Minimum expected input size for sanity check
}

// BackingArrayTestCases returns test cases for verifying that SQL processing
// functions don't return strings that pin large backing arrays.
// These cases use literal values so they work with all three APIs.
func BackingArrayTestCases() []BackingArrayTestCase {
	return []BackingArrayTestCase{
		{
			Name:         "large_comment_padding",
			Input:        "/*" + strings.Repeat(" ", 100*1024) + "*/ SELECT * FROM users WHERE id = 1",
			MinInputSize: 100 * 1024,
		},
		{
			Name:         "large_whitespace_padding",
			Input:        strings.Repeat(" ", 50*1024) + "SELECT id FROM orders WHERE x = 1" + strings.Repeat(" ", 50*1024),
			MinInputSize: 100 * 1024,
		},
		{
			Name:         "large_string_literal",
			Input:        "SELECT * FROM users WHERE bio = '" + strings.Repeat("x", 100*1024) + "'",
			MinInputSize: 100 * 1024,
		},
		{
			Name:         "huge_input",
			Input:        "/*" + strings.Repeat(".", 1024*1024) + "*/ SELECT 1",
			MinInputSize: 1024 * 1024,
		},
	}
}

// RunBackingArrayTests runs the backing array verification tests using the provided
// processing function. This is the main entry point for the shared test harness.
func RunBackingArrayTests(t *testing.T, name string, processFunc BackingArrayTestFunc) {
	testCases := BackingArrayTestCases()

	t.Run(name, func(t *testing.T) {
		for _, tc := range testCases {
			t.Run(tc.Name, func(t *testing.T) {
				// Sanity check on input size
				if len(tc.Input) < tc.MinInputSize {
					t.Errorf("input should be at least %d bytes, got %d", tc.MinInputSize, len(tc.Input))
				}

				result, err := processFunc(tc.Input)
				assertNoError(t, err)

				// Verify the output SQL doesn't share memory with input
				if stringSharesMemory(result.SQL, tc.Input) {
					t.Errorf("output SQL should not share memory with input")
				}

				// Verify metadata strings don't share memory with input (if metadata is returned)
				if result.Metadata != nil {
					for _, table := range result.Metadata.Tables {
						if stringSharesMemory(table, tc.Input) {
							t.Errorf("table name %q should not share memory with input", table)
						}
					}
					for _, comment := range result.Metadata.Comments {
						if stringSharesMemory(comment, tc.Input) {
							t.Errorf("comment should not share memory with input")
						}
					}
					for _, command := range result.Metadata.Commands {
						if stringSharesMemory(command, tc.Input) {
							t.Errorf("command %q should not share memory with input", command)
						}
					}
					for _, proc := range result.Metadata.Procedures {
						if stringSharesMemory(proc, tc.Input) {
							t.Errorf("procedure %q should not share memory with input", proc)
						}
					}
				}
			})
		}
	})
}

func TestShrinkBuilderString(t *testing.T) {
	t.Run("empty string does not pin builder buffer", func(t *testing.T) {
		var b strings.Builder
		b.Grow(48)
		b.WriteString("   ")
		got := shrinkBuilderString(&b, strings.TrimSpace(b.String()))
		if got != "" {
			t.Fatalf("expected empty string, got %q", got)
		}
		if unsafe.StringData(got) != nil {
			t.Errorf("expected nil backing pointer for empty string, got %p", unsafe.StringData(got))
		}
	})

	t.Run("oversized builder clones to release excess capacity", func(t *testing.T) {
		var b strings.Builder
		b.Grow(1024)
		b.WriteString("SELECT ?")
		raw := b.String()
		got := shrinkBuilderString(&b, raw)
		if got != raw {
			t.Fatalf("expected %q, got %q", raw, got)
		}
		if unsafe.StringData(got) == unsafe.StringData(raw) {
			t.Errorf("expected oversized builder string to be cloned")
		}
	})

	t.Run("tight builder reuses backing buffer without copying", func(t *testing.T) {
		var b strings.Builder
		b.Grow(100)
		b.WriteString(strings.Repeat("a", 90))
		raw := b.String()
		got := shrinkBuilderString(&b, raw)
		if got != raw {
			t.Fatalf("expected %q, got %q", raw, got)
		}
		if unsafe.StringData(got) != unsafe.StringData(raw) {
			t.Errorf("expected tight builder string to avoid cloning")
		}
	})

	t.Run("empty normalized and obfuscated outputs return nil backing pointer", func(t *testing.T) {
		commentOnly := "/* " + strings.Repeat("x", 32) + " */"
		whitespaceOnly := strings.Repeat(" ", 32)

		norm := NewNormalizer(WithCollectComments(false))
		obf := NewObfuscator()

		if got, _, err := norm.Normalize(commentOnly); err != nil || got != "" || unsafe.StringData(got) != nil {
			t.Errorf("Normalize(commentOnly) = %q (ptr=%p, err=%v), want empty with nil ptr", got, unsafe.StringData(got), err)
		}
		if got := obf.Obfuscate(whitespaceOnly); got != "" || unsafe.StringData(got) != nil {
			t.Errorf("Obfuscate(whitespaceOnly) = %q (ptr=%p), want empty with nil ptr", got, unsafe.StringData(got))
		}
		if got, _, err := ObfuscateAndNormalize(commentOnly, obf, norm); err != nil || got != "" || unsafe.StringData(got) != nil {
			t.Errorf("ObfuscateAndNormalize(commentOnly) = %q (ptr=%p, err=%v), want empty with nil ptr", got, unsafe.StringData(got), err)
		}
	})
}
