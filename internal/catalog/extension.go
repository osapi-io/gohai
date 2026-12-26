// Copyright (c) 2026 John Dewey

// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to
// deal in the Software without restriction, including without limitation the
// rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
// sell copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:

// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.

// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.

package catalog

import (
	"fmt"

	"github.com/osapi-io/gohai/internal/readlog"
	"github.com/osapi-io/gohai/pkg/gohai/collector"
	"github.com/osapi-io/gohai/pkg/gohai/source"
)

// ExtensionSpecs are the Specs of exts, the extensions that the binary has,
// such as one that gohai xbuild built: what each returns, what each reads
// on an empty host of each platform, with the reads of a host with content
// that collector.ContentReads gives, and what collector.Network says that
// it reads over the network. The reads of an empty host come from running
// each extension, as they do for a built-in.
func ExtensionSpecs(
	exts []collector.Extension,
) ([]Spec, error) {
	return extensionSpecs(exts, readlog.Sources)
}

// extensionSpecs is ExtensionSpecs with the empty host of each platform
// from host.
func extensionSpecs(
	exts []collector.Extension,
	host func(platform string) (source.Sources, *readlog.Log, error),
) ([]Spec, error) {
	if len(exts) == 0 {
		return []Spec{}, nil
	}
	list := func(src source.Sources) []collector.Collector {
		out := make([]collector.Collector, 0, len(exts))
		for _, e := range exts {
			out = append(out, e.NewWith(src))
		}

		return out
	}
	specs, err := buildSpecs(list, host)
	if err != nil {
		return nil, fmt.Errorf("describe the extensions: %w", err)
	}
	for i, e := range exts {
		t := e.FactType()
		specs[i].Package = t.PkgPath()
		specs[i].Constructor = fmt.Sprintf("collector.Of[%s].NewWith(src)", t)
		specs[i].Fields = fieldsOf(t)
	}

	return specs, nil
}
