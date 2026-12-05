# config/configtest

`config.Backend` 的内存实现，用于单测，不碰磁盘。

```go
import (
	"github.com/shuiping233/ohmygochore/config"
	"github.com/shuiping233/ohmygochore/config/configtest"
)

mem := configtest.New()
mem.Seed("config.json", []byte(`{"name":"demo"}`))

cfg, err := config.Open[Settings]("config.json", defaults,
	config.Options[Settings]{Backend: mem},
)
```

## API

```go
func New() *Memory

func (m *Memory) Seed(name string, data []byte)
func (m *Memory) Files() map[string][]byte
func (m *Memory) ReadFile(name string) ([]byte, error)
func (m *Memory) Stat(name string) (fs.FileInfo, error)
func (m *Memory) WriteFileAtomic(name string, data []byte, perm fs.FileMode) error
```

- `Seed` 预置文件；`Files` 返回副本，可以断言写出的内容。
- `Stat` 支持 `OpenFirst` 的存在性和同名冲突检测。
- `WriteFileAtomic` 只替换内存内容，不模拟临时文件/rename；原子写本身由库的 OS backend 测试覆盖。
- 如果测试需要真实权限/rename 行为，仍然用 `t.TempDir()` + 默认 backend。
