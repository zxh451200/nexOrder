import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'
import type { DocAction } from '@/pages/_shared/doc'

/** 与后端 internal/modules/expense 的 dto.go 对齐；金额是分（定点整数）。 */
export type { DocAction }

export type ExpenseKind = 'expense' | 'income'

export interface Expense {
  id: string
  code: string
  kind: ExpenseKind
  category: string
  partnerId: string
  partnerCode: string
  partnerName: string
  docDate: string
  amountCent: number
  method: string
  account: string
  status: string
  ownerId: string
  ownerName: string
  period: string
  remark: string
  actions: string[]
  editable: boolean
}

export interface ExpenseForm {
  kind: ExpenseKind
  category: string
  partnerId?: string
  docDate: string | null
  amountCent: number
  method: string
  account: string
  remark: string
}

export type ExpenseQuery = PageQuery & { kind?: string; status?: string }

const KEY = ['expense'] as const

export function useExpenseList(query: ExpenseQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Expense>>('/expenses', query),
    placeholderData: keepPreviousData,
  })
}

export function useExpense(id: string | undefined) {
  return useQuery({
    queryKey: [...KEY, 'detail', id ?? ''],
    queryFn: () => api.get<Expense>(`/expenses/${id}`),
    enabled: !!id,
  })
}

export function useSaveExpense() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: ExpenseForm }) =>
      id ? api.put<Expense>(`/expenses/${id}`, data) : api.post<Expense>('/expenses', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteExpense() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.del(`/expenses/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useExpenseAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: string }) => api.post<Expense>(`/expenses/${id}/${action}`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
