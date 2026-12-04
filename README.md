# goldendict-llm

[中文](README.zh.md) | English

GoldenDict external program written in Golang for translating with LLM API.

![preview.png](./resources/preview.png)

## 1. Usage

### 1.1 Download Executable

Download `goldendict-llm.exe` from [Release](https://github.com/gitsang/goldendict-llm/releases/latest)

### 1.2 Write Configuration File

You can define different Adapters to quickly switch by modifying the `adapter` field.

```yaml
adapter: siliconflow

adapters:
  openai:
    url: "https://api.openai.com/v1/chat/completions"
    token: "your-api-key-here"
    model: "gpt-3.5-turbo"
  siliconflow:
    url: "https://api.siliconflow.cn/v1/chat/completions"
    token: "your-api-key-here"
    model: "Qwen/Qwen2.5-7B-Instruct"
```

### 1.3 Configure Program in Dictionary

The command line should look like: `C:\GoldenDict\goldendict-llm.exe -c "C:\GoldenDict\config.yaml" "%GDWORD%"`

![add-external-program.png](./resources/add-external-program.png)

## 2. Streaming Output

Enabled by default. Dictionary entries appear block by block as the model generates them, instead of waiting for the whole answer.

No resident service is required: each lookup spawns a **one-shot** local server bound to a random loopback port, which exits as soon as the stream finishes. The parent process prints the page skeleton and exits immediately. No process is left behind after a lookup.

### 2.1 Disabling Streaming

Pass `--no-stream` on the command line, or set it in the configuration file:

```yaml
stream: false
```

This restores the original blocking output, identical to previous versions.

### 2.2 Notes

- Time to first token is still determined by the model. Streaming only delivers the remaining content progressively; it does not shorten the model's own latency.
- Word streaming relies on the model following the chunked JSON protocol. If it does not, rendering falls back to a single JSON document instead of showing nothing.
- The local server listens on `127.0.0.1` only and requires a one-shot access token.
