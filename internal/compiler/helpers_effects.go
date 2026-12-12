package compiler

func allocationFree(name string) bool {
	switch name {
	case "atl_move", "atl_zero", "atl_mul_wide", "atl_div_wide", "atl_leading_zeros", "atl_arena_alloc",
		"atl_is_class", "atl_find_table", "atl_error", "atl_error_drop", "atl_matches", "atl_text_drop", "atl_list_drop",
		"atl_thread_join", "atl_list_take", "atl_shared_release", "atl_shared_retain", "atl_fetch_add",
		"atl_text_equal", "atl_text_cmp", "atl_decimal_cmp", "atl_decimal_parse", "atl_float_parse", "atl_decimal_add",
		"atl_decimal_sub", "atl_decimal_mul", "atl_decimal_div", "atl_monotonic_ns",
		"atl_free", "atl_sin", "atl_cos", "atl_tan", "atl_floor", "atl_ceil", "atl_round", "atl_log", "atl_exp":
		return true
	}
	return false
}
