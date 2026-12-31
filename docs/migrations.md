# 迁移版本号登记表

> 由 `scripts/migration_number.py` 维护，不要手改；同一版本号只一行，出现过的号（含取消/改号废弃的）不再复用。
> 状态：已登记（写了任务/方案）→ 已建脚本（V*.sql 已写）→ 已合入；取消或改号也保留行。
> 规则见 `ai/knowledge/db-migrations.md`。

| 版本号 | 状态 | 任务 / 说明 | 登记日期 |
|---|---|---|---|
| V1 | 已合入 | 初始基线（V1__init.sql） | 2026-12-21 |
| V20261222_01 | 已合入 | product-thing-model：产品与物模型 1:1：产品自有物模型快照表 | 2026-12-22 |
| V20261222_02 | 已合入 | thing-model-contract：product thing model contract: 产品参数列 iot_product.params | 2026-12-22 |
| V20261222_03 | 已取消 | two-database-baseline：取消（新基线 V1 直接定义最终表结构，不发布删除迁移） | 2026-12-22 |
| V20261222_04 | 已合入 | two-database-baseline：时序库基线：TimescaleDB 超表、压缩、保留 | 2026-12-22 |
| V20261231_01 | 已建脚本 | iot-model-baseline：业务库租户权限与设备运行记录 | 2026-12-31 |
| V20261231_02 | 已建脚本 | iot-model-baseline：时序库租户与遥测来源 | 2026-12-31 |
