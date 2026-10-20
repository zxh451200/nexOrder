-- 审批轮次：驳回后重新提交会新起一轮待办，历史行留在表里当轨迹。
-- 只靠 id/时间判断「本轮」在转签（沿用旧行 id）与跨引擎时区上都不成立，
-- 因此显式落一列：提交时 max(round_no)+1，加签沿用当前待办轮次。
ALTER TABLE biz_flow_task ADD COLUMN round_no INT NOT NULL DEFAULT 1;
CREATE INDEX idx_biz_flow_task_round ON biz_flow_task (tenant_id, doc_type, doc_id, round_no);
