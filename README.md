# Indevolt Flex 本地只读插件（P021）
面向固定 EVCC 模板中的 SolidFlex 2000 Eco / SolidFlex 3000 AC / PowerFlex 2000 Eco / PowerFlex 3000 AC 非 PV 型号。Indevolt 官方开放数据 API port8080；唯一固定 RPC POST /rpc/Indevolt.GetData，查询只允许白名单只读点位；不发送写入/控制请求，不做充放电设定、SOC 限制或设备发现广播。免费任务，与 P001 GET 不同。
## 安装配置

正式签名目录按需安装；运营方须明确填写 `INDEVOLT_ALLOWED_CIDRS`，仅允许获授权的设备/API 目标 CIDR，无默认值，禁止 IPv4/IPv6 `/0`、管理及云元数据网段。正式镜像以非 root（UID:GID 65534:65534）运行，绑定状态每 10 秒同步，与设备采集周期独立。
通过 ThingsPanel 官方签名目录安装。仓库内镜像 ID 仅为配置示例；开发者可使用 Go 1.22+ 或 Docker 本地构建。配置 INDEVOLT_ALLOWED_CIDRS 仅精确 /32 或 /128 授权设备；SDK 托管平台身份、每设备 MQTT token；health /health:9001。
租户配置 host、port 默认8080、profile=battery 或 grid、auth_mode=none 或 digest（用户/口令必须成对提供，none 时不允许填写）、timeout/interval。Digest 支持 MD5、SHA256 和 qop auth（无降级），原始 GETData query URI 参与摘要。HTTP 明文局域网，仅限隔离可信 LAN。禁止使用公共网络。固定读点0 的实际 SN 与 profile 哈希形成原始设备号及 remote_id，原始 SN/凭据不暴露；绑定后每样本重验身份。
## 只读字段
- battery：6000 → battery_power_raw_w，6002 → soc_percent，6007 → battery_discharge_energy_kwh。
- grid：2101、2108 → ac_input_power_w、ac_output_power_w，grid_power_w = 输入−输出，2107 → ac_input_energy_kwh。
- 当前官方文档 6000 表示正放电、负充电；固定 EVCC 模板说明正充电、负放电。此冲突与 CT 安装/固件需真机核实，因此只发布原始有符号数值，不定义归一化方向、不猜测充放电。grid profile 仅在 CT 真实存在且点位有效时绑定；缺点位不伪造0。
## 边界
固定只读 JSON query，64KiB 响应限制、缺失/重复/非数值/越界 SOC/负累计电量拒绝，允许真实0。禁止代理、重定向、任意方法/URL/点位、链路本地/组播/未指定地址；DNS 全地址 allowlist 验证。失败离线退避，恢复在线，解绑停 worker。正式安装使用签名目录，现场核对设备固件及字段方向。
