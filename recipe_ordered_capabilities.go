package main

func recipeOrderedSteps() []string {
	return []string{"for_events", "for_range", "for_each", "let", "read", "put", "delete", "if", "require", "emit", "builder_begin", "builder_add", "builder_freeze", "builder_drop", "for_script_tokens"}
}
func recipeOrderedEvents() []string {
	return []string{"tx_begin", "input", "outputs_begin", "output", "tx_end"}
}
func recipeOrderedFunctions() []recipeFunctionCapability {
	arg := func(name string, types ...string) recipeArgumentCapability {
		return recipeArgumentCapability{Name: name, Types: types}
	}
	function := func(name, result string, args ...recipeArgumentCapability) recipeFunctionCapability {
		return recipeFunctionCapability{Name: name, Arguments: args, Result: recipeTypeSpec{Types: []string{result}}}
	}
	return []recipeFunctionCapability{
		function("grouped_find", "any", arg("entries", "list"), arg("key", "text")),
		function("cbor_item", "object", arg("value", "bytes"), arg("allow_trailing", "bool")),
		function("bytes_brotli", "object", arg("value", "bytes"), arg("max_output", "uint")),
		function("bytes_arc4", "object", arg("value", "bytes"), arg("key", "bytes")),
		function("json_item", "object", arg("value", "bytes"), arg("allow_trailing", "bool")),
		function("leb128_u128", "object", arg("value", "bytes"), arg("offset", "uint")),
		function("mul_uint", "uint", arg("left", "uint"), arg("right", "uint")),
		function("and", "bool", arg("left", "bool"), arg("right", "bool")), function("or", "bool", arg("left", "bool"), arg("right", "bool")),
		function("bit_and", "uint", arg("left", "uint"), arg("right", "uint")), function("uint_bytes_le", "any", arg("value", "uint"), arg("width", "uint")),
		function("bytes_sha256", "bytes", arg("value", "bytes")), function("bytes_reverse", "bytes", arg("value", "bytes")), function("bytes_trim_end", "bytes", arg("value", "bytes"), arg("byte", "uint")),
		function("object_set", "object", arg("object", "object"), arg("key", "text"), arg("value", "any")),
		function("script_token_at", "object", arg("script", "bytes"), arg("offset", "uint")), function("script_tokens", "object", arg("script", "bytes")),
		function("bytes_utf8", "any", arg("value", "bytes")), function("bytes_hex", "text", arg("value", "bytes")), function("bytes_u64_le", "any", arg("value", "bytes")),
		function("list_append", "list", arg("values", "list"), arg("value", "any")), function("list_concat", "list", arg("left", "list"), arg("right", "list")), function("object_find", "any", arg("object", "object"), arg("key", "text")),
		function("eq", "bool", arg("left", "text", "uint", "bool"), arg("right", "text", "uint", "bool")),
		function("not", "bool", arg("value", "bool")), function("present", "bool", arg("value", "any")),
		function("add_uint", "uint", arg("left", "uint"), arg("right", "uint")), function("sub_uint", "uint", arg("left", "uint"), arg("right", "uint")),
		function("add_money", "uint", arg("left", "uint"), arg("right", "uint")), function("sub_money", "uint", arg("left", "uint"), arg("right", "uint")),
		function("less_equal", "bool", arg("left", "uint"), arg("right", "uint")),
		function("outpoint", "text", arg("txid", "text"), arg("vout", "uint")),
		function("output_ref", "text", arg("height", "uint"), arg("tx_index", "uint"), arg("vout", "uint")),
		function("input_ref", "text", arg("height", "uint"), arg("tx_index", "uint"), arg("vin", "uint")),
		function("inscription_ref", "text", arg("height", "uint"), arg("tx_index", "uint"), arg("envelope_index", "uint")),
		function("bytes_length", "uint", arg("value", "bytes")),
		function("bytes_ascii", "any", arg("value", "bytes")),
		function("bytes_slice", "any", arg("value", "bytes"), arg("start", "uint"), arg("end", "uint")),
		function("bytes_concat", "bytes", arg("left", "bytes"), arg("right", "bytes")),
		function("bytes_equal", "bool", arg("left", "bytes"), arg("right", "bytes")),
		function("bytes_find", "any", arg("value", "bytes"), arg("needle", "bytes")),
		function("bytes_find_fold_ascii", "any", arg("value", "bytes"), arg("needle", "bytes")),
		function("decimal_parse", "any", arg("canonical_decimal", "bytes")),
		function("decimal_format", "text", arg("value", "uint")),
		function("text_concat", "text", arg("left", "text"), arg("right", "text")),
		function("media_type", "any", arg("content_type", "text", "bytes")),
		function("destination", "object", arg("script", "bytes")), function("retains", "bool", arg("height", "uint"), arg("script", "bytes")),
		function("payment_destination", "object", arg("script", "bytes")),
		function("bip30_exception", "bool", arg("height", "uint"), arg("block", "text"), arg("coinbase", "bool")),
		function("get", "any", arg("object", "object"), arg("key", "text")),
		function("list_length", "uint", arg("values", "list")), function("list_at", "any", arg("values", "list"), arg("index", "uint")), function("list_contains", "bool", arg("values", "list"), arg("needle", "text", "uint", "bool", "bytes", "missing")),
		function("range_empty", "ranges"), function("range_subsidy", "ranges", arg("height", "uint")),
		function("range_concat", "ranges", arg("left", "ranges"), arg("right", "ranges")),
		function("range_split", "object", arg("ranges", "ranges"), arg("value", "uint")),
		function("range_value", "uint", arg("ranges", "ranges")), function("range_at", "uint", arg("ranges", "ranges"), arg("offset", "uint")),
	}
}
