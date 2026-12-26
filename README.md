# RecWave · 配网录波分析

面向 10 kV 配电自动化终端（FTU/DTU）的 COMTRADE 故障录波分析软件：**Go + WebView2** 重构自 CAAP2008X 中元录波的核心分析流程，并针对配网现场做了增强。

- 可执行文件：`dist/RecWave.exe`（Windows 10/11 x64；优先使用系统 WebView2 Runtime，**未安装时自动改用本机 Chromium 内核浏览器（Edge / Chrome / Brave / 360 等）的 `--app` 独立窗口启动**，无需安装任何运行时）
- 重新构建：`go build -trimpath -ldflags "-H=windowsgui -s -w" -o dist/RecWave.exe .`

![RecWave 界面预览](docs/screenshots/main.png)

<p align="center"><sub>单击波形固定游标 A 后，右侧自动切换到「游标读数」显示该时刻全部通道数据</sub></p>

## 功能一览

| 需求 | 实现 |
|---|---|
| 鼠标所指时刻各参数 | 波形区悬停十字光标 + 浮窗：时刻（相对触发 / 绝对时钟）、全部模拟量瞬时值、开关量状态；通道左侧实时读数；**单击固定黄色游标 A 后，右侧自动切到「游标读数」页**：该时刻相对触发/绝对时钟/采样点序号/周波内相位、各模拟量瞬时值（插值）、以该时刻为中心的 1 个周波有效值与峰值、全部开关量状态（1 合/0 分高亮）；悬停浮窗同时给出与游标 A 的 Δt；再次单击同一位置或 Esc 取消 |
| 横向 / 纵向缩放 | 滚轮以鼠标为中心缩放时间轴；Ctrl+滚轮缩放鼠标所在通道幅值；工具栏按钮、总览条拖动 / 点击、双击复位；平移模式或按住中键拖动平移 |
| 框选区域分析 | 左键拖动框选区间 → 右侧“选区测量”：各通道真有效值、基波有效值、最大幅值（峰值）、峰峰值、直流、基波相位、THD；正序 / 负序 / 零序分量与相角；零序功率方向 |
| 相位差比较 | “相位差”页任选两个通道（或常用配对），给出 Δφ、幅值、相角、相量图；电压–电流自动判定滞后 / 超前（感性 / 容性）；**零序电压–零序电流自动按零序功率方向解释区内 / 区外** |
| 故障类型算法 | 自动事件检测 + 判据树：弱信号、瞬时脉冲、失压 / 信号消失、小电流接地（弧光 / 金属性 / 过渡电阻大）、单相接地短路、两相相间短路、两相接地短路、三相短路(接地)、单相断线、电压暂降 / 暂升 / 异常、正常；每条结论均列出判据实测值与数据质量提示 |
| 现场痛点 1：进出线接反 | 左侧“电流接线校正”：勾选“进出线接反（常用）”= IA↔IC 互换 + 三相及零序电流反 180°；也可单独勾选。仅作用于分析 / 初判（波形仍为原始采样），切换后自动重新分析整个工作区 |
| 现场痛点 2：批量录波 | 只保留一个「打开录波文件（.cfg）」按钮（不再有单独的“打开文件夹”入口）：选择任意 `.cfg` 后，其所在文件夹自动作为工作区，左侧列出该目录下全部 `.cfg`，并发预分析并给每份文件标注初判类型 / 区内外 / 置信度；支持搜索、按接地 / 短路 / 失压扰动 / 正常筛选、子文件夹递归；“导出汇总”生成 CSV 汇总表；“导出报告”生成含波形截图与全部判据的 HTML 报告 |
| 应用图标 | 自绘录波主题图标（`icon/app.ico`），已嵌入 exe 资源（`rsrc_windows_amd64.syso`）、窗口标题栏、任务栏与页面 favicon |
| 启动方式回退 | 启动前先查注册表判定 WebView2 Runtime；缺失（或 `-browser` 参数 / 环境变量 `RECWAVE_BROWSER=1`）时自动寻找本机 Chromium 内核浏览器，以 `--app=<本地地址>` + 独立 `--user-data-dir`（`%APPDATA%\RecWave\BrowserProfile`）+ 指定窗口尺寸/居中位置启动无地址栏的独立应用窗口；找不到任何 Chromium 浏览器时退回系统默认浏览器。页面通过 `/api/alive` SSE 长连接上报存活，窗口关闭约 3.5 秒后后台服务自动退出 |
| 其他 | 通道映射弹窗（手动指定三相电压 / 电流、零序通道，支持无零序通道时由三相量派生）、算法说明弹窗、GBK/UTF-8 cfg 容错、二进制 / ASCII 数据、1991 / 1999 版式、配置持久化（%APPDATA%\RecWave） |

## 启动方式（WebView2 缺失自动回退）

1. 默认：检测到系统已安装 WebView2 Runtime → 用 WebView2 原生窗口打开界面。
2. 回退：未检测到 WebView2 Runtime（注册表 Evergreen 客户端项 `pv` 为空或 `0.0.0.0`）→ 按 `msedge.exe` → `chrome.exe` → Brave → Chromium → Vivaldi → 360 极速 / QQ / 360 安全 / 搜狗 / Opera 的优先级查找浏览器（注册表 App Paths + 常见安装路径），以如下方式启动独立应用窗口：
   `浏览器.exe --app=http://127.0.0.1:<端口>/?open=... --user-data-dir=%APPDATA%\RecWave\BrowserProfile --window-size=W,H --window-position=X,Y --no-first-run --no-default-browser-check --disable-background-mode --disable-features=Translate`
   - 使用独立配置目录，不干扰用户日常浏览器窗口、书签与登录状态；
   - `--app` 模式无地址栏与标签页，标题栏、任务栏、窗口尺寸与普通桌面程序一致；
   - 页面加载后建立 `/api/alive` 长连接（SSE）；窗口关闭后连接断开，后台服务在 3.5 秒宽限（容忍刷新页面）后自动退出，不会残留进程。
3. 若机器没有任何 Chromium 内核浏览器，则退回系统默认浏览器打开；同样在页面全部关闭后退出。
4. 调试：`RecWave.exe -browser` 可强制走浏览器 `--app` 回退路径（本机即使装有 WebView2 也生效）。


1. 双击 `dist/RecWave.exe`（也可把某个 `.cfg` 或文件夹路径作为命令行参数传入）。
2. 点击“打开录波文件（.cfg）”，选择任意一份录波（例如 `...\深度融合FTU\COMTRADE\0` 下的某个 `.cfg`）；其所在文件夹会自动成为工作区，左侧列出全部带初判结论的文件，点击切换查看。
3. 波形区：悬停读数、滚轮缩放时间、Ctrl+滚轮缩放幅值、左键拖动框选后右侧自动切到“选区测量”。
4. 现场若为开关进线侧 / 出线侧接反，在左侧勾选“进出线接反（常用）”，工作区初判与当前诊断立即按校正后的电流重算。
5. 右上“导出报告”与工作区标题栏“导出汇总”通过系统保存对话框输出文件并用默认浏览器 / 表格软件打开。

## 样例数据初判结果（提供目录 `COMTRADE\0`，16 份）

| 文件（关键字） | 初判 | 方向 | 置信度 | 说明 |
|---|---|---|---|---|
| 0109 | 失压 / 信号消失 | — | 72% | 相电压、电流同时降至零（零序电压通道残留） |
| 0203 | 弧光接地（间歇性） | 区外 | 55% 中 | 零序电压 / 电流冲击；相电压通道几乎为零，提示量纲不匹配、疑似零序加量试验 |
| 0207 / 0208 | 正常 | — | 88% | 分 / 合闸操作，无明显扰动 |
| 0235 | 电压暂降（电流无明显变化） | — | 58% | 电压由零突升后衰减，电流近零 |
| 0305 / 0306 / 0309 | 弱扰动 | — | 60% | 电压电流均极小，未达故障判据 |
| 0343 | 弧光接地（间歇性） | 区内 | 55% 中 | 零序电流 THD 高、过零“零休”约 2.7 ms；按零序无功 Q₀>0 判区内 |
| 0347–0353 | 两相相间短路（B、C 相） | 区内 | 56% 中 | 正序功率方向 φ≈30°；提示三相电压无跌落，疑似二次加量试验 |
| 0375 / 0376 | 瞬时脉冲扰动 | — | 62% | 约 3 ms 电压脉冲 |
| 1762 | 正常 | — | 88% | 微弱漂移 |

> 校正“进出线接反”后：0343 方向翻转为区外；0347–0353 故障相变为 A、B 相且方向翻转为区外（验证了相别互换 + 180° 反相的校正逻辑）。

## 目录结构

```
recwave/
  main.go            程序入口：本地 HTTP 服务 + WebView2 窗口 / 浏览器回退调度
  browser.go         WebView2 Runtime 注册表检测、Chromium 浏览器定位、--app 启动参数、/api/alive 会话保活
  browser_test.go    --app 参数与浏览器探测单元测试
  comtrade.go        COMTRADE cfg/dat 解析（GBK/UTF-8、二进制/ASCII、时标、开关量）
  signal.go          DFT/谐波、有效值、分位数等
  analyze.go         事件检测、通道映射与接线校正、稳态特征、方向判别、分类判据树、选区测量
  server.go          REST API、目录工作区并发初判与缓存、配置持久化、/api/alive SSE 存活连接
  win_dialogs.go     系统文件打开 / 保存对话框
  icon/              应用图标（app.ico / PNG 预览）；rsrc_windows_amd64.syso 为嵌入的资源
  analyze_test.go    样例录波回归测试（可用环境变量 RECWAVE_SAMPLES 指向样例目录）
  synthetic_test.go  合成波形测试：金属性接地 / 区外 / 弧光 / 两相短路 / 三相短路及电流反向
  corr_test.go       接线校正测试
  web/               前端（index.html / style.css / app.js，原生 JS + Canvas，无构建依赖）
  docs/screenshots/  README 用界面截图（主界面 / 选区测量）
  tools/cdp_test.js  无头 Edge 自动化验收脚本（悬停 / 框选 / 相位差 / 缩放 / 校正 / 报告生成）
  dist/RecWave.exe   发布版可执行文件
```

## 构建与测试

环境：Go 1.23+、Windows 10/11 x64（纯 Go，无 CGO；`github.com/jchv/go-webview2` 已内嵌 WebView2Loader，无需额外 DLL）。

```bat
:: 1) 图标资源（仓库已带 rsrc_windows_amd64.syso；仅修改图标后需要重新生成）
go install github.com/akavel/rsrc@latest
rsrc -ico icon/app.ico -o rsrc_windows_amd64.syso

:: 2) 构建发布版（无控制台窗口）
go build -trimpath -ldflags "-H=windowsgui -s -w" -o dist/RecWave.exe .

:: 3) 测试：合成波形（金属性接地 / 区外 / 弧光 / 两相短路 / 三相短路及电流反向）、接线校正、--app 参数
go test .

:: 4) 可选：用真实样例目录跑回归（未设置且 ./samples 不存在时自动跳过样例测试）
set RECWAVE_SAMPLES=D:\path\to\COMTRADE\0
go test -run TestSamples -v .
```

无头自动化验收脚本在 `tools/`（Node 18+，通过 Edge/Chrome 远程调试驱动真实鼠标事件）：先运行 `RecWave.exe -no-gui -port 18766`，再执行 `node tools/cdp_test.js http://127.0.0.1:18766/ "<某个.cfg路径>"`。

## 已知局限

- 判据阈值（U₀/Un≥0.15、弧光评分权重、THD 满分 12%/25%、零休 0.80 ms、故障电流下限 0.6、大电流单相接地 30 A 等）为通用工程经验值，可在 `analyze.go` 调整以匹配本地接地方式与定值。
- 事件检测假设录波中扰动状态与基线状态可区分；极微弱渐变或极长录波（数万点以上）的交互性能会下降，但功能可用。
- 相电压通道未接入而仅接入零序电压 / 电流的录波（如样例 0343、0203）只能依据零序量与波形畸变判别，界面会给出“量纲 / 变比不匹配”等提示并降低置信度。
- 仅支持 Windows：优先 WebView2；未安装 WebView2 Runtime 时需本机存在 Chromium 内核浏览器（Edge / Chrome / Brave / 360 等）才能以 `--app` 独立窗口运行，否则退回系统默认浏览器标签页。浏览器回退模式会首次创建约 40 MB 的独立配置目录 `%APPDATA%\RecWave\BrowserProfile`。
