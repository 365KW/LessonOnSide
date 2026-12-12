# Tauri 客户端

教师端和学生端是两套独立 Tauri 2 客户端，共用一个 Cargo workspace 和 `shell` 库。

```
src/
  Cargo.toml          workspace
  package.json        TypeScript 构建脚本
  tsconfig.base.json  共享 TS 配置
  shell/              共享窗口 + daemon 拉起逻辑
  teacher/
    ui/               教师端界面源码（main.tsx 入口 + pages/ 页面组件）
      index.html
      styles.css
    dist/             Vite 构建产物（嵌入 Tauri，gitignore）
  student/
    ui/               学生端界面源码（main.tsx 入口 + pages/ 页面组件）
      index.html
      software.html
      software.js
    dist/
  server/             Go daemon
  target/             构建产物（gitignore）
```

## 构建与运行

先构建 daemon，否则教师端只会显示找不到 `losd` 的提示：

```bash
make -C server build
npm install            # 首次
npm run build          # Vite 构建到 teacher/dist、student/dist
cargo build
cargo run -p lessononside-teacher
cargo run -p lessononside-student
```

开发界面时可单独启动 Vite：

```bash
npm run dev:teacher
npm run dev:student
```

## 前端结构

- React 19 + TypeScript + Ant Design 6，Vite 打包；页面用 `react-router-dom`（HashRouter），客户端状态用 `zustand`。
- `index.html`：只保留 `#root` 挂载点。
- `styles.css`：在原有黑白极简布局上保留页面骨架样式，颜色变量换成 `docs/01-前端方案.md` 的色板；Ant Design 的主题在 `../shared/theme.ts` 中映射到同一套色板。
- `main.tsx`：入口，挂载 `I18nProvider`、Ant Design `ConfigProvider` 和 `HashRouter`。
- `App.tsx`：路由表与启动时的会话恢复。
- `api.ts`：daemon API 客户端；`store.ts`：zustand 状态（只持久化必要字段）。
- `pages/`：按功能拆分的页面组件；`components/`：布局与通用组件。
- `../shared/`：两端共用的 i18n Context、Ant Design 主题、时间/文件格式化与 API 错误文案。
- `../locales/`：翻译文件是 `en.json` / `zh-CN.json`，`npm run i18n` 校验两边 key 一致。
- 两个 app 各有独立的 Vite 配置（`vite.teacher.config.ts`、`vite.student.config.ts`），输出到各自的 `dist/`。

## daemon 联动

| 行为 | 说明 |
|---|---|
| 教师端启动 | 在 `127.0.0.1:8787` 拉起 `losd`，SQLite 放在 Tauri app data 目录 |
| 教师端关闭 | `RunEvent::Exit` 时停止自己拉起的 daemon |
| 已有 daemon | 端口已监听时不再启动第二个 |
| 学生端 | 不拉起 daemon，只连接已有课堂 daemon |
| `LOSD_URL` | 设置后视为外部 daemon，不拉起 |
| `LOSD_BIN` | 指定 `losd` 路径 |
| `LOSD_ADDR` | 覆盖监听地址 |

多机课堂：启动教师端前设置 `LOSD_ADDR=0.0.0.0:8787`，学生端在 Settings 里填教师机 IP。默认只监听 `127.0.0.1`，适合单机演示。

`losd` 解析顺序：

1. `LOSD_BIN`
2. 客户端可执行文件同目录的 `losd`
3. 开发目录 `src/server/bin/losd`

## 当前边界

- 教师端已开放 Classroom / Management / Guide / Testing / Typing / Interactions / Messages；学生端已开放 Classroom / Guide / Testing / Typing / DM / Profile / Settings。
- 教师/学生登录、Classroom、学生 Home 已接 daemon；学生 Home 和顶部班级状态通过 SSE 跟随上课状态。
- 学生在登录页用教师生成的班级注册码自助注册；同一班级同一机器只能注册一次。
- 计算机身份：Rust 读取本机 machine-id + MAC 生成指纹，计算机名对应教师维护的座位顺序；服务端绑定指纹，硬件更换后由教师 `Reset fingerprint` 重新登记。
- 客户端 `device.json` 保存当前指纹和历史指纹；服务端是最终绑定方。
- 学生登录页顶部显示当前班级 / 上课状态，不再填写班级；班级只能由教师修改。
- 学生设置显示当前服务器地址；修改连接需要教师生成的临时机房管理码。
- Guide / Testing / Typing / Quick response / DM 已接入 daemon；评测与统计都在服务端完成。
- 登录页、标题、空状态已去掉 Demo / 占位内容。
- 默认教师账号：`teacher / demo`。学生不预置账号。
- 首次使用先由教师 `Settings → Computer roster` 按座位顺序录入计算机名，再生成 `Class enrollment code`。
- 学生端默认连接 `127.0.0.1:8787`；机房环境用临时机房管理码解锁后填写服务器地址。
- 机器更换/重装后：教师打开该座位抽屉，`Reset fingerprint`；学生重新登录或注册即登记新指纹。
- 未配置打包（`bundle.active=false`）；发布时把 `losd` 作为 sidecar 放到可执行文件旁。