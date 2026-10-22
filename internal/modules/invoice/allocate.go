package invoice

import "math/big"

// allocateByWeight 把 total（分，可为负）按 weights 的占比分摊到每一行。
//
// 规则与发票暂估回冲一致：前 n-1 行按占比四舍五入（half-up，负数远离零），
// 最后一行吸收全部取整残差，保证 Σ结果 == total。
// 权重为 0 或全为 0 时，差额全部落在最后一行：没有金额的明细不参与分摊，
// 但又不能把残差丢掉，否则「调整合计 == 发票与单据差额」这条账就对不上。
func allocateByWeight(total int64, weights []int64) []int64 {
	out := make([]int64, len(weights))
	if len(weights) == 0 {
		return out
	}
	var sum int64
	for _, w := range weights {
		if w > 0 {
			sum += w
		}
	}
	if sum == 0 {
		out[len(out)-1] = total
		return out
	}
	var allocated int64
	for i := 0; i < len(weights)-1; i++ {
		if weights[i] <= 0 {
			continue
		}
		q := mulDivRoundHalfUp(total, weights[i], sum)
		out[i] = q
		allocated += q
	}
	out[len(out)-1] = total - allocated
	return out
}

// absCent 把明细金额转成分摊权重。红字入库的明细金额可能为负，
// 占比按绝对值算；调整额的正负由 total 决定，不受单行金额符号影响。
func absCent(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// mulDivRoundHalfUp 计算 total*weight/sum，half-up 且负数远离零。
// 用 big.Int 避免金额相乘溢出；金额是分，但累计到 int64 上限仍可能相乘溢出。
func mulDivRoundHalfUp(total, weight, sum int64) int64 {
	if sum == 0 {
		return 0
	}
	n := new(big.Int).Mul(big.NewInt(total), big.NewInt(weight))
	d := new(big.Int).SetInt64(sum)
	if d.Sign() < 0 {
		d.Neg(d)
	}
	neg := n.Sign() < 0
	if neg {
		n.Neg(n)
	}
	n.Add(n, new(big.Int).Rsh(d, 1))
	q := new(big.Int).Div(n, d)
	if neg {
		return -q.Int64()
	}
	return q.Int64()
}
