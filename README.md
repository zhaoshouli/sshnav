# sshnav

**SSH Navigator** — 好看、好用的终端 SSH 导航工具。

从 `~/.ssh/config` 列出并连接主机，支持配置增删改、临时连接与加密历史。灵感来自 [sshs](https://github.com/quantumsheep/sshs)。

## 功能

- 列出具体 Host（忽略 `Host *` 等模式块）
- 回车连接（`ssh <alias>`，结束后回到列表）
- **临时连接**（`t`）：不写 `~/.ssh/config`，支持密码（输入隐藏）或密钥，并记入历史；可勾选登录后 `sudo -i` 到 root（自动填入密码）
- **历史连接**：回车前询问是否 `sudo -i`；`~/.sshnav/history.json` 加密存密码；列表 Source 可能显示 `历史/密/sudo`
- 同一用户多开 sshnav 时，历史与密钥文件用 flock + 原子写，避免互相覆盖或写坏
- `a` / `e` / `d` 对配置主机增删改；对历史条目 `e` 打开临时表单（密码留空=保持原密码），`d` 只删历史
- `/` 搜索过滤
- 跟随 `Include`：编辑/删除写回源文件；新建追加到主配置末尾
- 定点改块，保留块内其它指令（如 `ProxyJump`）
- 每次写入 config 前生成时间戳备份（`config.bak.YYYYMMDD-HHMMSS.nnnnnnnnn`）

v1 可编辑字段：`Host`、`HostName`、`User`、`Port`、`IdentityFile`

## 要求

- Go 1.22+
- 系统已安装 `ssh`

## 安装

```bash
go install github.com/zhaoshouli/sshnav@latest
```

或本地构建：

```bash
go build -o sshnav .
```

## 使用

```bash
./sshnav
./sshnav --config /path/to/ssh_config
```

### 快捷键

| 按键 | 作用 |
|------|------|
| `↑`/`↓` 或 `j`/`k` | 选择 |
| `Enter` | SSH 连接 |
| `c` | 复制 SSH 命令到剪贴板 |
| `p` | 复制已保存的密码到剪贴板（仅历史/临时连接） |
| `t` | 临时连接（不写 config） |
| `/` | 搜索 |
| `a` | 新增配置 Host |
| `e` | 编辑（配置或历史） |
| `d` | 删除（配置或历史） |
| `h` | 打开全部快捷键说明 |
| `q` | 退出 |

列表底部只显示常用键；完整说明按 `h`。

## License

MIT
