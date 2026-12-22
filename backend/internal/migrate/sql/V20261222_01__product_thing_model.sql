-- 产品与物模型 1:1：每个产品拥有自己的物模型定义（从内置模板复制生成的快照）。
-- iot_product.model_id 保留为产品自有模型标识（创建时取产品编码），设备仍通过产品关联模型。

CREATE TABLE iot_thing_model (
    product_id BIGINT      PRIMARY KEY REFERENCES iot_product (id) ON DELETE CASCADE,
    model_id   VARCHAR(64) NOT NULL UNIQUE,
    definition JSONB       NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
