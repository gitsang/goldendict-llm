# goldendict-llm

[中文](README.zh.md) | English

GoldenDict external program written in Golang for translating with LLM API.

![preview](./resources/preview.gif)

## 1. Usage

### 1.1 Download Executable

Download `goldendict-llm.exe` from [Release](https://github.com/gitsang/goldendict-llm/releases/latest)

### 1.2 Write Configuration File

You can define several providers and switch by editing the `model` field. Its format is `provider/model-name`, split on the **first slash only**, so model names may themselves contain slashes.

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

`models` records which models a provider offers; the top-level `model` decides which one is actually used.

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

## 3. Disabling Model Reasoning (reasoning_effort)

Reasoning models emit tens of seconds of thinking before the first content token, which looks like a stall during a lookup. If your upstream supports it, disable it per provider:

```yaml
providers:
  my-gateway:
    url: "https://your-gateway.example.com/v1/chat/completions"
    token: "your-api-key-here"
    models:
      - "your-reasoning-model"
    reasoning_effort: "none"
```

The value is forwarded verbatim; common values are `none` / `minimal` / `low` / `medium` / `high`. **Leave it unset to omit the parameter entirely.**

This is per-provider rather than a global default because not every upstream accepts the parameter, and some return 400 for unknown fields. Set it only on gateways you have verified.

Measured against one gateway serving `deepseek-flash`: with `none`, reasoning frames dropped from 817 to 0, time to first content went from **9.03s to 1.29s**, and total time from **11.32s to 3.31s**, with the output structure unchanged. On that same gateway `enable_thinking: false` and `thinking: {type: disabled}` had no effect — only `reasoning_effort` worked. Verify against your own upstream.
