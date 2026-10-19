package report

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"nextorder--git/core/datascope"
	"nextorder--git/internal/pkg/reportset"
	"nextorder--git/pkg/idgen"
)

// Actor 是运行/导出时的操作者身份。租户来自令牌上下文，数据范围每次重新解析：
// 异步任务的参数里只放身份（用户 id 与是否超管），范围在执行时算，
// 这样角色改了之后重试也不会带着旧范围把别人的单据算进合计。
type Actor struct {
	UserID   idgen.ID
	TenantID idgen.ID
	Super    bool
}

// Engine 返回当前连接的方言。mariadb 在 Go 侧就是 mysql 驱动，无需第三份表达式。
func (s *Service) Engine() reportset.Engine { return reportset.EngineOf(s.db.Dialector.Name()) }

// scopeWhere 生成「先裁剪」用的 WHERE 条件。
//
// 顺序是这套报表存在的理由：条件进 WHERE，因此在 GROUP BY / SUM 之前生效。
// 若把范围条件放到聚合之后（HAVING）或拿全量聚合再过滤，受限操作者看到的合计里
// 仍然含无权单据的金额 —— 进销存里最典型的一类正确性事故。
//
// 列名取自注册表里的字面量（ds.OwnerCol / ds.DeptCol），取值全部走 ? 占位符，
// 写法与 core/datascope 的 UserIDCond、internal/modules/sales 的 scopedDocs 一致。
func scopeWhere(ds *reportset.Dataset, tenantID int64, sc *datascope.Scope) (conds []string, args []any, applied bool) {
	conds = []string{ds.Main + ".tenant_id = ?"}
	args = []any{tenantID}
	if !ds.Scoped() {
		// 快照表没有归属列（biz_stock 按 goods/warehouse/batch 存当前量），
		// 这里如实返回 applied=false，让调用方与前端把「未裁剪」说出来。
		return conds, args, false
	}
	if sc == nil || !sc.Limited() {
		return conds, args, false
	}
	applied = true
	if len(sc.Depts) == 0 {
		conds = append(conds, ds.OwnerCol+" = ?")
		return conds, append(args, int64(sc.UserID)), applied
	}
	conds = append(conds, "("+ds.OwnerCol+" = ? OR "+ds.DeptCol+" IN ? OR "+ds.OwnerCol+
		" IN (SELECT id FROM sys_user WHERE deleted_at IS NULL AND dept_id IN ?))")
	args = append(args, int64(sc.UserID), sc.Depts, sc.Depts)
	return conds, args, applied
}

// Run 按报表定义出列 / 行 / 合计。
//
// 定义里的 group_by / metrics / filters 全部是注册名，编译成 SQL 由 reportset 完成；
// 未注册的名字在这里就会被拒（400），根本走不到数据库。
func (s *Service) Run(ctx context.Context, m *Report, sc *datascope.Scope, limit int) (*RunResult, error) {
	ds, ok := reportset.Lookup(m.Dataset)
	if !ok {
		return nil, badReq("未注册的数据集：" + m.Dataset)
	}
	if !m.Enabled {
		return nil, badReq("报表已停用：" + m.Name)
	}
	tid, err := tenantOf(ctx)
	if err != nil {
		return nil, err
	}
	conds, args, applied := scopeWhere(ds, tid, sc)

	// 出数路径用严格解码：定义损坏必须报错，不能静默出一张没有分组的合计。
	groupBy, err := decodeListStrict(m.GroupBy)
	if err != nil {
		return nil, err
	}
	metrics, err := decodeListStrict(m.Metrics)
	if err != nil {
		return nil, err
	}
	filterConds, err := decodeCondsStrict(m.Filters)
	if err != nil {
		return nil, err
	}
	q := reportset.Query{
		Dataset: ds.Name,
		GroupBy: groupBy,
		Metrics: metrics,
		Conds:   filterConds,
		Limit:   limit,
	}
	built, err := reportset.Build(ds, s.Engine(), q, conds, args)
	if err != nil {
		return nil, err
	}

	rows, err := s.query(ctx, built.SQL, built.Args)
	if err != nil {
		return nil, err
	}
	totals, err := s.queryTotals(ctx, built.TotalSQL, built.TotalArgs, built.MetricUnits)
	if err != nil {
		return nil, err
	}

	cols := built.Columns
	if err := s.enrich(ctx, tid, cols, rows); err != nil {
		return nil, err
	}
	// 名称列要进元数据，否则前端动态表头不知道多出来的这几列叫什么。
	cols = withNameColumns(cols)

	res := &RunResult{
		Code: m.Code, Name: m.Name, Dataset: ds.Name, DatasetTitle: ds.Title,
		Columns: cols, Rows: rows, Total: int64(len(rows)), Totals: totals,
		Limit: built.Limit, Truncated: len(rows) >= built.Limit,
		ScopeApplied: applied, ExecutedAt: time.Now().UTC(),
	}
	return res, nil
}

// query 执行一条聚合语句并把驱动返回值收敛成报表的行类型。
//
// 这里刻意不走 GORM 的 map 扫描：聚合列在两个引擎回来的原生类型不一样
// （MySQL 的 SUM(bigint) 是 decimal 文本、PostgreSQL 是 numeric 文本），
// 自己收口才能保证「度量恒为 int64」这条口径，也才能在小数出现时直接报错而不是悄悄四舍五入。
func (s *Service) query(ctx context.Context, sqlText string, args []any) ([]Row, error) {
	rows, err := s.db.WithContext(ctx).Raw(sqlText, args...).Rows()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return readRows(rows)
}

func (s *Service) queryTotals(ctx context.Context, sqlText string, args []any, units map[string]string) (map[string]int64, error) {
	rows, err := s.db.WithContext(ctx).Raw(sqlText, args...).Rows()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out, err := readRows(rows)
	if err != nil {
		return nil, err
	}
	totals := make(map[string]int64, len(units))
	if len(out) == 0 {
		return totals, nil
	}
	for k, v := range out[0] {
		if _, ok := units[k]; !ok {
			continue
		}
		n, err := asInt64(v)
		if err != nil {
			return nil, fmt.Errorf("合计列 %s: %w", k, err)
		}
		totals[k] = n
	}
	return totals, nil
}

// readRows 把 *sql.Rows 读成 []Row。值类型只可能是 int64 / string / nil / time.Time(文本化)。
func readRows(rows *sql.Rows) ([]Row, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []Row{}
	for rows.Next() {
		raw := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(Row, len(cols))
		for i, name := range cols {
			v, err := normalizeCell(raw[i])
			if err != nil {
				return nil, fmt.Errorf("列 %s: %w", name, err)
			}
			row[name] = v
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// normalizeCell 把驱动返回的原始值收敛成三种：int64、string、nil。
//
// 关键约束：整数列的文本形式必须**不含小数点**。出现了就说明某个聚合表达式在某引擎里
// 落到了 decimal（典型是 MySQL 用 `/` 而不是 DIV），宁可在这一行报错，
// 也不许把带尾差的数当成「分」返回给前端。
func normalizeCell(v any) (any, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case int64:
		return x, nil
	case int:
		return int64(x), nil
	case int32:
		return int64(x), nil
	case uint64:
		return int64(x), nil
	case bool:
		if x {
			return int64(1), nil
		}
		return int64(0), nil
	case []byte:
		return normNumberOrText(string(x))
	case string:
		return normNumberOrText(x)
	case time.Time:
		return x.UTC().Format("2006-01-02 15:04:05"), nil
	case sql.NullString:
		if !x.Valid {
			return nil, nil
		}
		return normNumberOrText(x.String)
	case sql.NullInt64:
		if !x.Valid {
			return nil, nil
		}
		return x.Int64, nil
	default:
		return nil, fmt.Errorf("不支持的聚合返回类型 %T（报表只允许整数与文本）", v)
	}
}

// normNumberOrText 判断一段文本是整数还是普通字符串文本。
// MySQL/PostgreSQL 的 SUM(bigint) 会以 decimal 文本回来，这里把它转回 int64；
// 分桶结果（'2026-03'）与编码（'approved'）也是文本，原样返回。
func normNumberOrText(s string) (any, error) {
	t := strings.TrimSpace(s)
	if t == "" {
		return "", nil
	}
	if isNumericText(t) {
		if strings.ContainsAny(t, ".eE") {
			// 带小数点或科学计数：不再是「分」，是浮点中间量泄漏出来的形状。
			if n, err := strconv.ParseFloat(t, 64); err == nil && n == float64(int64(n)) {
				return int64(n), nil
			}
			return nil, fmt.Errorf("聚合结果不是整数：%q", s)
		}
		n, err := strconv.ParseInt(t, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("聚合结果不是整数：%q", s)
		}
		return n, nil
	}
	return s, nil
}

// isNumericText 报告文本是否是十进制整数（可带一个前导负号）。
func isNumericText(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[0] == '-' || s[0] == '+' {
		i = 1
	}
	if i >= len(s) {
		return false
	}
	for ; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// asInt64 把已经收敛过的值读成 int64（nil 记 0：空表合计就是 0）。
func asInt64(v any) (int64, error) {
	switch x := v.(type) {
	case nil:
		return 0, nil
	case int64:
		return x, nil
	case string:
		if strings.TrimSpace(x) == "" {
			return 0, nil
		}
		n, err := strconv.ParseInt(x, 10, 64)
		if err != nil {
			return 0, errors.New("不是整数：" + x)
		}
		return n, nil
	}
	return 0, fmt.Errorf("不是整数值 %T", v)
}

// withNameColumns 在维度列后面插入本包补出来的名称列（_name / _code）。
func withNameColumns(cols []reportset.Column) []reportset.Column {
	out := make([]reportset.Column, 0, len(cols)*2)
	for _, c := range cols {
		out = append(out, c)
		if c.Role != "dimension" || c.Lookup == "" {
			continue
		}
		out = append(out, reportset.Column{Key: c.Key + "_name", Label: c.Label + ".name", Role: "dimension", Kind: reportset.KindText})
		if lookupHasCode[c.Lookup] {
			out = append(out, reportset.Column{Key: c.Key + "_code", Label: c.Label + ".code", Role: "dimension", Kind: reportset.KindText})
		}
	}
	return out
}
