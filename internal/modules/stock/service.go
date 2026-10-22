package stock

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/bizdoc"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// Service 是库存内核的业务层。
//
// 依赖的三个内核包都是只读的：bizdoc 取号、bizperiod 期间闸（作为 docflow.Guard）、
// docflow 状态机。审核动作一律走 docflow.Apply，不在本包里自己改 status。
type Service struct {
	db    *gorm.DB
	seq   *bizdoc.Sequencer
	guard docflow.Guard
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db, seq: bizdoc.New(db), guard: bizperiod.New(db)}
}

// DB 暴露句柄给测试与同包的服务装配（不对外提供写接口）。
func (s *Service) DB() *gorm.DB { return s.db }

func badReq(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

func conflict(msg string) error { return response.Conflict("error.conflict").WithMsg(msg) }

// tenantID 取当前租户。HTTP 入口由框架中间件注入；异步任务与测试用 tenant.With 显式带上。
func tenantID(ctx context.Context) (int64, error) {
	id, ok := tenant.From(ctx)
	if !ok {
		return 0, response.BadRequest("error.bad_request").WithMsg("缺少租户上下文")
	}
	return int64(id), nil
}

// stockKeyOf 组一条台账坐标。
func stockKeyOf(tid int64, goodsID, whID, batchID idgen.ID) stockKey {
	return stockKey{tenantID: tid, goodsID: goodsID, warehouseID: whID, batchID: batchID}
}

// goodsInfo 是记账要用的商品档案（计价方法 + 保质期）。
type goodsInfo struct {
	ID            idgen.ID
	Name          string
	Unit          string
	CostMethod    string
	ShelfLifeDays int
}

// loadGoods 批量取商品档案。缺失商品直接报错：没有计价方法就无法记账，不允许按默认值猜。
func (s *Service) loadGoods(ctx context.Context, tx *gorm.DB, ids []idgen.ID) (map[idgen.ID]goodsInfo, error) {
	out := make(map[idgen.ID]goodsInfo, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []goodsRow
	if err := tx.WithContext(ctx).Where("id IN ?", idList(ids)).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("stock: 查商品档案失败: %w", err)
	}
	for _, r := range rows {
		m := strings.TrimSpace(r.CostMethod)
		if m == "" {
			m = costMovingAvg // 出厂商品没选计价方法时按移动加权，与字典第一项一致
		}
		if !validCostMethod(m) {
			return nil, badReq("商品 " + r.Code + " 的计价方法 " + m + " 不在字典 biz_cost_method 内")
		}
		out[r.ID] = goodsInfo{ID: r.ID, Name: r.Name, Unit: r.Unit, CostMethod: m, ShelfLifeDays: r.ShelfLifeDays}
	}
	if len(out) != len(ids) {
		missing := make([]string, 0, len(ids))
		for _, id := range ids {
			if _, ok := out[id]; !ok {
				missing = append(missing, id.String())
			}
		}
		return nil, badReq("商品不存在或不属于本租户：" + strings.Join(missing, ","))
	}
	return out, nil
}

// idList 把 idgen.ID 转成 int64 切片，供 GORM 的 IN 条件使用。
func idList(ids []idgen.ID) []int64 {
	out := make([]int64, 0, len(ids))
	for _, v := range ids {
		out = append(out, int64(v))
	}
	return out
}

func ids64(ids []idgen.ID) []int64 { return idList(ids) }

// namePair 是「带出名称」的结果，避免前端拿裸 ID 再查一次。
type namePair struct {
	goods map[idgen.ID]string
	wh    map[idgen.ID]string
}

// loadNames 按出现过的 goods_id / warehouse_id 批量取名字。
// 仓库与商品属别的泳道模块，这里只读 biz_ 表，不 import 那些包。
func (s *Service) loadNames(ctx context.Context, tx *gorm.DB, goodsIDs, whIDs []idgen.ID) (namePair, error) {
	np := namePair{goods: map[idgen.ID]string{}, wh: map[idgen.ID]string{}}
	if len(goodsIDs) > 0 {
		var rows []goodsRow
		if err := tx.WithContext(ctx).Select("id", "code", "name", "spec").Where("id IN ?", idList(goodsIDs)).Find(&rows).Error; err != nil {
			return np, fmt.Errorf("stock: 查商品名失败: %w", err)
		}
		for _, r := range rows {
			name := strings.TrimSpace(r.Name)
			if r.Spec != "" {
				name = name + " / " + r.Spec
			}
			np.goods[r.ID] = name
		}
	}
	if len(whIDs) > 0 {
		var rows []struct {
			ID   idgen.ID
			Name string
		}
		if err := tx.WithContext(ctx).Table("biz_warehouse").Select("id", "name").
			Where("id IN ?", idList(whIDs)).Find(&rows).Error; err != nil {
			return np, fmt.Errorf("stock: 查仓库名失败: %w", err)
		}
		for _, r := range rows {
			np.wh[r.ID] = r.Name
		}
	}
	return np, nil
}

// scopeOwner 取操作者作为单据归属人的默认值（请求不指定 owner 时用）。
func scopeOwner(scope *datascope.Scope) int64 {
	if scope == nil {
		return 0
	}
	return int64(scope.UserID)
}

// scopeCond 把数据范围条件拼进查询。scope 为 nil 或 All 时不加条件。
func scopeCond(scope *datascope.Scope, col string, q *gorm.DB) (*gorm.DB, bool) {
	if !scope.Limited() {
		return q, false
	}
	cond, args, ok := scope.UserIDCond(col)
	if !ok || cond == "" {
		return q, false
	}
	return q.Where(cond, args...), true
}

// periodKeyOf 由单据日期算会计期间（YYYY-MM），与 bizperiod 的口径一致。
func periodKeyOf(docDate time.Time) string { return bizperiod.Key(docDate) }

// idemScopeMax 是 Idempotency-Key 请求头的长度上限。
// 流水的 idem_key 是 VARCHAR(64)，还要装下明细行 id（雪花最长 19 位）与分隔冒号，所以留出余量。
const idemScopeMax = 40

// normalizeIdemScope 校验并规整幂等键前缀；空串表示本次不带幂等键。
func normalizeIdemScope(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	if len(v) > idemScopeMax {
		return "", badReq("Idempotency-Key 不能超过 " + strconv.Itoa(idemScopeMax) + " 个字符")
	}
	// 只允许常见的安全字符，避免键里出现影响索引比较的空格/控制字符。
	for _, r := range v {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return "", badReq("Idempotency-Key 只允许字母、数字、减号、下划线与点")
		}
	}
	return v, nil
}

// lineIdemKey 由幂等前缀与明细行 id 组一条流水的幂等键；前缀为空则返回 nil（写 NULL）。
func lineIdemKey(scope string, lineID idgen.ID, tag string) *string {
	if scope == "" {
		return nil
	}
	v := scope + ":" + tag + lineID.String()
	return &v
}

// isNotFound 判 GORM 的未命中，用于把「单据不存在」翻成 404。
func isNotFound(err error) bool { return errors.Is(err, gorm.ErrRecordNotFound) }

// errDocGone 是统一的单据不存在错误。
func errDocGone() error { return response.NotFound("error.not_found") }
