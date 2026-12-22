-- 产品参数：按物模型 productParams 校验后的值（如 outputCount），支撑 PRODUCT_COUNT 模块实例展开。
ALTER TABLE iot_product ADD COLUMN params JSONB NOT NULL DEFAULT '{}'::jsonb;
