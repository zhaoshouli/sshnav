# sshnav

**SSH Navigator** — 好看、好用的终端 SSH 导航工具。

从 `~/.ssh/config` 列出并连接主机，支持配置增删改、临时连接与加密历史。灵感来自 [sshs](https://github.com/quantumsheep/sshs)。

编译出一个二进制即可使用，运行时只依赖系统已安装的 `ssh`。

## 功能

- 列出具体 Host（忽略 `Host *` 等模式块）；Port 为空时列表显示 `22`
- 回车连接（配置主机用 `ssh <alias>`；结束后回到列表）
- **临时连接**（`t`）：不写 `~/.ssh/config`，支持密码（输入隐藏）或密钥，并记入历史；可勾选登录后 `sudo -i` 到 root（自动填入密码）
- **历史连接**：回车前询问是否 `sudo -i`；密码加密存在 `~/.sshnav/history.json`；列表 Source 可能显示 `历史/密/sudo`
- `a` / `e` / `d` 对配置主机增删改；对历史条目 `e` 打开临时表单（密码留空=保持原密码），`d` 只删历史；编辑历史会原地更新，不会多出一行
- `/` 搜索过滤；`r` 重新加载配置与历史
- `c` 复制 SSH 命令到剪贴板；`p` 复制已保存密码（仅历史/临时；配置主机没有存密码）
- 底部按状态显示常用键（空列表优先「创建」，选中后显示连接/复制）；完整快捷键按 `h`
- 跟随 `Include`：编辑/删除写回源文件；新建追加到主配置末尾
- 定点改块，保留块内其它指令（如 `ProxyJump`）
- 每次写入 config 前生成时间戳备份（`config.bak.YYYYMMDD-HHMMSS.nnnnnnnnn`）
- 配置 Host / HostName 不允许中文或非 ASCII（OpenSSH 会拒绝）；临时连接的 Label 可用中文
- 连接约 12 秒无响应会失败并回到列表；失败时给出可操作提示（超时、拒绝、认证失败、主机密钥变更等）
- 远端 shell 的非 0 退出（例如 `exit` 前最后一条命令失败）不会误报成密码错误；仅 `ssh` 自身退出码 255 视为连接失败
- 同一用户多开 sshnav 时，历史与密钥文件用 flock + 原子写，避免互相覆盖或写坏

v1 可编辑字段：`Host`、`HostName`、`User`、`Port`、`IdentityFile`

## 数据位置

| 路径 | 内容 |
|------|------|
| `~/.ssh/config` | 配置主机（以及它 `Include` 的文件） |
| `~/.sshnav/history.json` | 临时/历史连接 |
| `~/.sshnav/master.key` | 密码加密用的本地密钥 |

若存在旧目录 `~/.config/sshnav/`，首次启动会自动迁到 `~/.sshnav/`。

## 要求

- Go 1.22+（仅本地编译需要）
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
| `Home` / `End` | 跳到首行 / 末行 |
| `Enter` | SSH 连接 |
| `c` | 复制 SSH 命令到剪贴板 |
| `p` | 复制已保存的密码到剪贴板（仅历史/临时连接） |
| `t` | 临时连接（不写 config） |
| `/` | 搜索 |
| `a` | 新增配置 Host |
| `e` | 编辑（配置或历史） |
| `d` | 删除（配置或历史） |
| `r` | 重新加载 |
| `h` | 打开 / 关闭全部快捷键说明 |
| `q` | 退出 |

列表底部只显示当前状态下最常用的键；完整说明按 `h`。

连接失败后的提示会说明原因和改法，例如主机密钥变更时会提示执行 `ssh-keygen -R <主机>`。确认是你方重装/换机后再清旧密钥，不要盲目自动接受。

## License

MIT
