-- 加签/转签的轨迹列：转签记录原审批人，加签记录发起人；transfer_note 保留转签原因
-- （comment 列归裁决意见，转签时不能覆盖它）。
ALTER TABLE biz_flow_task ADD COLUMN origin_approver_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE biz_flow_task ADD COLUMN added_by BIGINT NOT NULL DEFAULT 0;
ALTER TABLE biz_flow_task ADD COLUMN transfer_note VARCHAR(255) NOT NULL DEFAULT '';
