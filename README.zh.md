# goldendict-llm

中文 | [English](README.md)

使用 Golang 编写的 GoldenDict 外部程序，用于对接 LLM API 进行翻译。

![preview](./resources/preview.gif)

## 1. 使用方式

### 1.1 下载可执行文件

从 [Release](https://github.com/gitsang/goldendict-llm/releases/latest) 中下载 `goldendict-llm.exe`

### 1.2 编写配置文件

你可以定义多个 Provider，通过修改 `model` 字段快速切换。`model` 的格式是 `provider/模型名`，**只按第一个 `/` 分割**，因此模型名本身可以带斜杠。

```yaml
model: siliconflow/Qwen/Qwen2.5-7B-Instruct

providers:
  openai:
    url: "https://api.openai.com/v1/chat/completions"
    token: "your-api-key-here"
    models:
      - "gpt-3.5-turbo"
  siliconflow:
    url: "https://api.siliconflow.cn/v1/chat/completions"
    token: "your-api-key-here"
    models:
      - "Qwen/Qwen2.5-7B-Instruct"
```

`models` 列出该 Provider 可用的模型，便于记录与查阅；实际使用哪个由顶层 `model` 决定。

### 1.3 在词典中配置程序

命令行应该类似如下：`C:\GoldenDict\goldendict-llm.exe -c "C:\GoldenDict\config.yaml" "%GDWORD%"`

![add-external-program.png](./resources/add-external-program.png)

## 2. 流式输出

默认开启。词条内容会随模型生成逐块出现在词典面板里，而不是等整份回答生成完再一次性显示。

实现上不需要常驻服务：每次查词由主进程派生一个**一次性**本地服务，绑定随机回环端口，流式推送完毕后自行退出；主进程打印页面骨架后立即退出。查词结束后系统中不残留进程。

### 2.1 关闭流式

命令行加 `--no-stream`，或在配置文件中设置：

```yaml
stream: false
```

关闭后回到原有的阻塞式输出，行为与旧版本一致。

### 2.2 说明

- 首字延迟仍由模型的 time-to-first-token 决定，流式只是让后续内容逐块补齐，不会缩短模型本身的思考时间。
- 词条流式依赖模型按分块 JSON 协议输出；若模型未遵守，会自动回退为整份 JSON 渲染，不会空白。
- 仅支持 Windows 与类 Unix 桌面环境；本地服务只监听 `127.0.0.1`，并带一次性访问令牌。

## 3. 关闭模型思考（reasoning_effort）

思考型模型会先输出几十秒的思考内容再吐正文，在查词场景下表现为长时间「卡住」。若上游支持，可按 Provider 关闭：

```yaml
providers:
  my-gateway:
    url: "https://your-gateway.example.com/v1/chat/completions"
    token: "your-api-key-here"
    models:
      - "your-reasoning-model"
    reasoning_effort: "none"
```

取值原样透传给上游，常见为 `none` / `minimal` / `low` / `medium` / `high`。**留空则不发送该参数**。

之所以做成 per-provider 而非全局默认：并非所有上游都认这个参数，部分服务对未知参数直接返回 400。请只在对支持的网关上设置。

实测某网关的 `deepseek-flash`：设置 `none` 后思考分片从 817 帧降到 0，首个正文 **9.03s → 1.29s**，总耗时 **11.32s → 3.31s**，输出结构完整性不变。同一网关上 `enable_thinking: false`、`thinking: {type: disabled}` 等写法均无效，只有 `reasoning_effort` 生效——具体以你的上游为准。

## 4. 常见问题

### 文章里显示 "Failed to fetch"

GoldenDict-ng 默认禁止加载其他站点的子资源（"禁止加载外部内容"），插件的流式 `fetch` 请求 `127.0.0.1` 会被拦截。两种解决办法：

1. **加白名单（推荐）**——在 GoldenDict-ng 配置目录（含 `config`、`gd_log.txt` 的那个目录）新建名为 `whitelist` 的文件，写入一行 `127.0.0.1`，重启 GoldenDict-ng。
2. **关闭该选项**——首选项 → 网络 → 取消勾选"禁止加载外部内容"，重启。

白名单文件只在启动时读取，两种方案都需要重启。排查时可查看 `gd_log.txt`，若出现 `Blocked external link: "http://127.0.0.1:.../events?t=..."` 即为此问题。
