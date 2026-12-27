# P021 验收记录
- 查重 GitHub ThingsPanel 267 仓，无 Indevolt；开放 PR 0；本地无匹配；公开市场可见20条无匹配，不保证未公开记录。P001 GET-only，不支持此固定 POST/Digest/点位读法。
- 厂商官方 https://docs.indevolt.com/docs/hardware/open-data/http-api/ （Indevolt.GetData POST、只读点0 SN string、2101 输入W、2108输出W、2107累计输入kWh、6000 W、6002 %、6007累计放电kWh）。固定 EVCC 458a0261dd771587cf944ce4dc2971eade9f9942 templates/definition/meter/indevolt-battery.yaml，免费、无赞助，参考 MIT。官方点6000描述与 EVCC 正负方向相反，只保留 raw W；真实设备确认后才能解释。无控制/写操作。
- 实际 HTTP 模拟校验固定请求 query、无 body、Digest 真实 MD5 challenge response 与完整 query URI、none 模式不泄漏凭据、重定向/allowlist拒绝、严格 JSON、真实零与负值、SN/profile分离、SOC范围验证。
- SDK HTTP health/form/discovery/control refusal；原始 device_number 和 remote_id 与平台命名空间分离；模拟认证管理 API，独立 token、失败恢复、解绑。
- Dot cloud 若无 Mosquitto，额外 loopback TCP MQTT fixture 解析实际 Paho CONNECT 鉴权、QoS1 PUBLISH/PUBACK 和真实字段/online；不是直接 sink，不冒充生产 broker 或平台 ACL。Mosquitto opt-in 若环境缺失会跳过。
- Go测试/race/vet记录见 test-results.txt；实际平台验收尚待 Linux CI，真机未验收，正式镜像和市场未提交。
