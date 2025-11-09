// Copyright 2025 The Hugo Authors. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package typst converts Typst documents to HTML using the Typst CLI as an external helper.
// TODO: instead of shelling out to Typst CLI, could use some FFI interface instead:
// * https://forum.typst.app/t/daktilo-a-go-package-that-uses-a-c-ffi-to-typst/6530/1
// * https://codeberg.org/sbinet/daktilo
package typst

import (
	"bytes"
	"path/filepath"

	"github.com/gohugoio/hugo/common/hexec"
	"github.com/gohugoio/hugo/htesting"
	"github.com/gohugoio/hugo/identity"
	"github.com/gohugoio/hugo/markup/converter"
	"github.com/gohugoio/hugo/markup/internal"
)

// Provider is the package entry point.
var Provider converter.ProviderProvider = provider{}

type provider struct{}

func (p provider) New(cfg converter.ProviderConfig) (converter.Provider, error) {
	return converter.NewProvider("typst", func(ctx converter.DocumentContext) (converter.Converter, error) {
		return &typstConverter{
			ctx: ctx,
			cfg: cfg,
		}, nil
	}), nil
}

type typstConverter struct {
	ctx converter.DocumentContext
	cfg converter.ProviderConfig
}

func (c *typstConverter) Convert(ctx converter.RenderContext) (converter.ResultRender, error) {
	b, err := c.getTypstContent(ctx.Src, c.ctx)
	if err != nil {
		return nil, err
	}
	// Strip outer HTML (head/body) wrappers that Typst may include so Hugo
	// templates can wrap the content themselves.
	stripped := stripHTMLWrapper(b)
	return converter.Bytes(stripped), nil
}

func (c *typstConverter) Supports(feature identity.Identity) bool {
	return false
}

// getTypstContent calls typst as an external helper to convert Typst to HTML.
func (c *typstConverter) getTypstContent(src []byte, ctx converter.DocumentContext) ([]byte, error) {
	logger := c.cfg.Logger
	binaryName := getTypstBinaryName()
	if binaryName == "" {
		logger.Println("typst not found in $PATH: Please install.\n",
			"                 Leaving typst content unrendered.")
		return src, nil
	}

	// Set --root to the directory of the .typ file for correct asset resolution.
	typstRoot := ""
	if ctx.Filename != "" {
		typstRoot = filepath.Dir(ctx.Filename)
	} else if ctx.DocumentName != "" {
		typstRoot = filepath.Dir(ctx.DocumentName)
	}
	args := []string{"compile", "--format", "html", "--features", "html"}
	if typstRoot != "" {
		args = append(args, "--root", typstRoot)
	}
	args = append(args, "-", "-")
	return internal.ExternallyRenderContent(c.cfg, ctx, src, binaryName, args)
}

const typstBinary = "typst"

func getTypstBinaryName() string {
	if hexec.InPath(typstBinary) {
		return typstBinary
	}
	return ""
}

// Supports returns whether Typst is installed on this computer.
func Supports() bool {
	hasBin := getTypstBinaryName() != ""
	if htesting.SupportsAll() {
		if !hasBin {
			panic("typst not installed")
		}
		return true
	}
	return hasBin
}

// stripHTMLWrapper tries to remove surrounding <!DOCTYPE>, <html>, <head> and
// <body> wrappers and return the inner HTML. If no <body> tag is found, it
// will try to remove outer <html> tags. If nothing matches, the original
// content is returned.
func stripHTMLWrapper(b []byte) []byte {
	if len(b) == 0 {
		return b
	}

	lb := bytes.ToLower(b)

	// Try to find <body ...> ... </body>
	bi := bytes.Index(lb, []byte("<body"))
	if bi != -1 {
		// find the end of the opening <body...> tag
		endOpen := bytes.IndexByte(lb[bi:], '>')
		if endOpen != -1 {
			start := bi + endOpen + 1
			// find last </body>
			end := bytes.LastIndex(lb, []byte("</body>"))
			if end != -1 && end > start {
				return b[start:end]
			}
		}
	}

	// If no <body> tag present, do not attempt to strip anything.
	return b
}
