from utils.compression import TokenCompressor


def test_token_compression_basic():
    tc = TokenCompressor()
    original = "Extract the following data from the webpage content: description pattern format"
    compressed = tc.compress(original)
    assert len(compressed) <= len(original)


def test_create_field_mapping_generates_aliases():
    tc = TokenCompressor()
    schema = {"type": "object", "properties": {"title": {"type": "string"}}}
    mapping = tc.create_field_mapping(schema)
    assert isinstance(mapping, dict)
