// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lazy

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/cas"
)

func TestStoreIndexesOnlyVerifiedFiles(t *testing.T) {
	st, err := cas.Open(filepath.Join(t.TempDir(), "objects"))
	if err != nil {
		t.Fatal(err)
	}
	content := strings.Repeat("staged content ", 4000)
	fd, err := os.Create(filepath.Join(t.TempDir(), "staged"))
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	fd.WriteString(content)
	sum := sha256.Sum256([]byte(content))
	honest, claimed := "sha256:"+hex.EncodeToString(sum[:]), "sha256:"+strings.Repeat("ab", 32)
	for _, digest := range []string{claimed, honest} {
		if _, err := (&Reader{}).store(st, &file{digest: digest, size: int64(len(content)), fd: fd}); err != nil {
			t.Fatal(err)
		}
	}
	st.Sync()
	if _, ok := st.File(claimed); ok {
		t.Error("content was indexed under a digest it does not have")
	}
	if _, ok := st.File(honest); !ok {
		t.Error("verified content was not indexed")
	}
}
