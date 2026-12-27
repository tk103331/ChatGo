package memory

import (
	"fmt"
	"path/filepath"
	"testing"
)

func BenchmarkMemorySearch2000(b *testing.B) {
	st, err := Open(filepath.Join(b.TempDir(), "memory.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close()
	for i := 0; i < 2000; i++ {
		_, _ = st.Remember("/w", "", fmt.Sprintf("项目偏好 %d 使用 Go 和 SQLite 存储", i), "project", "c")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		items, err := st.Search("/w", "", "Go SQLite", 5)
		if err != nil || len(items) == 0 {
			b.Fatal(err)
		}
	}
}
