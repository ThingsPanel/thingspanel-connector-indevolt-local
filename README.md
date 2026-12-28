# Indevolt Flex 本地只读插件（P021）
面向固定 EVCC 模板中的 SolidFlex 2000 Eco / SolidFlex 3000 AC / PowerFlex 2000 Eco / PowerFlex 3000 AC 非 PV 型号。Indevolt 官方开放数据 API port8080；唯一固定 RPC POST /rpc/Indevolt.GetData，查询只允许白名单只读点位；不发送写入/控制请求，不做充放电设定、SOC 限制或设备发现广播。免费任务，与 P001 GET 不同。
## 安装配置
Go 1.22+：go build -trimpath -o /tmp/indevolt-local .；docker build -t indevolt-local:local .。镜像示例 ID 为占位，需替换实际构建 Linux 架构/ID，通过 ThingsPanel 官方 Agent 签名目录安装。配置 INDEVOLT_ALLOWED_CIDRS 仅精确 /32 或 /128 授权设备；SDK 托管平台身份、每设备 MQTT token；health /health:9001。
租户配置 host、port 默认8080、profile=battery 或 grid、auth_mode=none 或 digest（用户/口令必须成对提供，none 时不允许填写）、timeout/interval。Digest 支持 MD5、SHA256 和 qop auth（无降级），原始 GETData query URI 参与摘要。HTTP 明文局域网，仅限隔离可信 LAN。禁止使用公共网络。固定读点0 的实际 SN 与 profile 哈希形成原始设备号及 remote_id，原始 SN/凭据不暴露；绑定后每样本重验身份。
## 只读字段
- battery：6000 → battery_power_raw_w，6002 → soc_percent，6007 → battery_discharge_energy_kwh。
- grid：2101、2108 → ac_input_power_w、ac_output_power_w，grid_power_w = 输入−输出，2107 → ac_input_energy_kwh。
- 当前官方文档 6000 表示正放电、负充电；固定 EVCC 模板说明正充电、负放电。此冲突与 CT 安装/固件需真机核实，因此只发布原始有符号数值，不定义归一化方向、不猜测充放电。grid profile 仅在 CT 真实存在且点位有效时绑定；缺点位不伪造0。
## 边界
固定只读 JSON query，64KiB 响应限制、缺失/重复/非数值/越界 SOC/负累计电量拒绝，允许真实0。禁止代理、重定向、任意方法/URL/点位、链路本地/组播/未指定地址；DNS 全地址 allowlist 验证。失败离线退避，恢复在线，解绑停 worker。真实平台和真机未验收、未正式发布。

## 1.0.1 原版目录兼容性测试候选（非正式发布）

仅测试独立分支，不改变已审批 1.0.0 镜像或正式目录。按原版打包器要求使用 UID/GID 65534:65534，运营方必须显式填写 INDEVOLT_ALLOWED_CIDRS 精确批准的设备目标 CIDR，无默认值、拒绝 /0，未配置时不启动托管插件。隔离实验台经官方 API 显式提供 fixture CIDR，非生产默认配置。Go 业务源代码不变。正式目录白名单扩展、签名与平台发布须另行验证。
