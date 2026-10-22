import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'

export interface Account {
  code: string
  name: string
  category: string
  direction: string
}

export interface TrialRow {
  code: string
  name: string
  category: string
  openingDebitCent: number
  openingCreditCent: number
  periodDebitCent: number
  periodCreditCent: number
  closingDebitCent: number
  closingCreditCent: number
}

export interface TrialBalance {
  period: string
  rows: TrialRow[]
  totalDebitCent: number
  totalCreditCent: number
  balanced: boolean
}

export interface StatementRow {
  code: string
  name: string
  amountCent: number
}

export interface IncomeStatement {
  period: string
  rows: StatementRow[]
  revenueCent: number
  expenseCent: number
  profitCent: number
}

export interface BalanceSheet {
  period: string
  assets: StatementRow[]
  liabilities: StatementRow[]
  equity: StatementRow[]
  totalAssetsCent: number
  totalLiabilitiesCent: number
  totalEquityCent: number
  currentProfitCent: number
  differenceCent: number
  balanced: boolean
}

export interface OpeningView {
  accountCode: string
  accountName: string
  debitCent: number
  creditCent: number
  remark: string
}

export interface OpeningItem {
  accountCode: string
  debitCent: number
  creditCent: number
  remark?: string
}

const KEY = ['gl'] as const

export function useAccounts() {
  return useQuery({ queryKey: [...KEY, 'accounts'], queryFn: () => api.get<Account[]>('/gl/accounts') })
}

export function useTrialBalance(period: string) {
  return useQuery({
    queryKey: [...KEY, 'trial', period],
    queryFn: () => api.get<TrialBalance>('/gl/trial-balance', { period }),
    placeholderData: keepPreviousData,
  })
}

export function useIncomeStatement(period: string) {
  return useQuery({
    queryKey: [...KEY, 'income', period],
    queryFn: () => api.get<IncomeStatement>('/gl/income-statement', { period }),
    placeholderData: keepPreviousData,
  })
}

export function useBalanceSheet(period: string) {
  return useQuery({
    queryKey: [...KEY, 'balance', period],
    queryFn: () => api.get<BalanceSheet>('/gl/balance-sheet', { period }),
    placeholderData: keepPreviousData,
  })
}

export function useOpenings(period: string, enabled: boolean) {
  return useQuery({
    queryKey: [...KEY, 'openings', period],
    queryFn: () => api.get<OpeningView[]>('/gl/openings', { period }),
    enabled,
  })
}

export function useClosePeriod() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (period: string) => api.post('/gl/period-close', { period }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useReopenPeriod() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (period: string) => api.post('/gl/period-reopen', { period }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useCloseYear() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (year: string) => api.post('/gl/year-close', { year }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useReopenYear() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (year: string) => api.post('/gl/year-reopen', { year }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useSaveOpenings() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: { period: string; items: OpeningItem[] }) => api.put('/gl/openings', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
