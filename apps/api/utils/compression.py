import re
from typing import Dict, List, Tuple
import json


class TokenCompressor:
    """Compress prompts and content to reduce LLM token usage"""
    
    def __init__(self):
        self.html_mappings = {
            "class": "cls",
            "style": "sty",
            "href": "h",
            "src": "s",
            "alt": "a",
            "title": "t",
            "data-": "d-",
            "aria-": "ar-",
            "onclick": "oc",
            "onload": "ol",
            "javascript": "js",
            "function": "fn",
            "return": "ret",
            "document": "doc",
            "element": "el",
            "innerHTML": "iH",
            "addEventListener": "aEL",
            "querySelector": "qS",
            "getElementById": "gBI",
            "className": "cN",
            "appendChild": "aC",
            "removeChild": "rC",
        }
        
        self.schema_mappings = {
            "required": "req",
            "optional": "opt",
            "description": "desc",
            "type": "typ",
            "string": "str",
            "integer": "int",
            "boolean": "bool",
            "array": "arr",
            "object": "obj",
            "properties": "props",
            "minimum": "min",
            "maximum": "max",
            "minLength": "minL",
            "maxLength": "maxL",
            "pattern": "pat",
            "format": "fmt",
            "default": "def",
            "enum": "en",
            "items": "itm"
        }
        
        self.content_patterns = [
            (r'\s+', ' '),
            (r'\n\s*\n', '\n'),
            (r'<!--.*?-->', ''),
            (r'<script[^>]*>.*?</script>', '', re.DOTALL),
            (r'<style[^>]*>.*?</style>', '', re.DOTALL),
            (r'<noscript[^>]*>.*?</noscript>', '', re.DOTALL),
            (r'&nbsp;', ' '),
            (r'&amp;', '&'),
            (r'&lt;', '<'),
            (r'&gt;', '>'),
            (r'&quot;', '"'),
            (r'&#39;', "'"),
        ]
    
    def compress(self, text: str, aggressive: bool = False) -> str:
        """Compress text to reduce token count"""
        compressed = text
        
        compressed = self._apply_content_patterns(compressed)
        
        compressed = self._compress_html_js(compressed)
        
        compressed = self._compress_schema_terms(compressed)
        
        if aggressive:
            compressed = self._aggressive_compression(compressed)
        
        return compressed.strip()
    
    def _apply_content_patterns(self, text: str) -> str:
        """Apply regex patterns to clean and compress content"""
        for pattern, replacement, *flags in self.content_patterns:
            if flags:
                text = re.sub(pattern, replacement, text, flags=flags[0])
            else:
                text = re.sub(pattern, replacement, text)
        return text
    
    def _compress_html_js(self, text: str) -> str:
        """Compress HTML and JavaScript terms"""
        for full_term, abbrev in self.html_mappings.items():
            pattern = r'\b' + re.escape(full_term) + r'\b'
            text = re.sub(pattern, abbrev, text, flags=re.IGNORECASE)
        return text
    
    def _compress_schema_terms(self, text: str) -> str:
        """Compress schema-related terminology"""
        for full_term, abbrev in self.schema_mappings.items():
            pattern = r'\b' + re.escape(full_term) + r'\b'
            text = re.sub(pattern, abbrev, text)
        return text
    
    def _aggressive_compression(self, text: str) -> str:
        """Apply aggressive compression techniques"""
        filler_words = [
            'please', 'kindly', 'exactly', 'precisely', 'carefully',
            'make sure', 'ensure that', 'be sure to', 'remember to'
        ]
        
        for filler in filler_words:
            pattern = r'\b' + re.escape(filler) + r'\b'
            text = re.sub(pattern, '', text, flags=re.IGNORECASE)
        
        phrase_replacements = {
            'extract the following': 'extract:',
            'return the extracted data as': 'return as',
            'if a field cannot be found': 'if missing',
            'according to the schema': 'per schema',
            'from the webpage content': 'from content',
            'the following data': 'data',
            'information from': 'info from',
            'structured data': 'data',
        }
        
        for phrase, replacement in phrase_replacements.items():
            pattern = re.escape(phrase)
            text = re.sub(pattern, replacement, text, flags=re.IGNORECASE)
        
        text = re.sub(r'\s+', ' ', text)
        text = re.sub(r':\s+', ':', text)
        text = re.sub(r',\s+', ',', text)
        
        return text
    
    def compress_json_schema(self, schema: Dict) -> Dict:
        """Compress JSON schema by abbreviating keys"""
        if isinstance(schema, dict):
            compressed = {}
            for key, value in schema.items():
                abbrev_key = self.schema_mappings.get(key, key)
                compressed[abbrev_key] = self.compress_json_schema(value)
            return compressed
        elif isinstance(schema, list):
            return [self.compress_json_schema(item) for item in schema]
        else:
            return schema
    
    def create_field_mapping(self, original_schema: Dict) -> Dict[str, str]:
        """Create mapping of original field names to compressed versions"""
        mapping = {}
        
        def extract_fields(obj, prefix=""):
            if isinstance(obj, dict):
                for key, value in obj.items():
                    full_key = f"{prefix}.{key}" if prefix else key
                    
                    if key not in self.schema_mappings:
                        abbrev = self._create_field_abbreviation(key)
                        mapping[full_key] = abbrev
                    
                    extract_fields(value, full_key)
            elif isinstance(obj, list):
                for i, item in enumerate(obj):
                    extract_fields(item, f"{prefix}[{i}]")
        
        extract_fields(original_schema)
        return mapping
    
    def _create_field_abbreviation(self, field_name: str) -> str:
        """Create abbreviation for custom field names"""
        field_name = re.sub(r'^(get|set|is|has|can|should|will|could)_?', '', field_name, flags=re.IGNORECASE)
        field_name = re.sub(r'_(name|id|url|date|time|count|list|info|data)$', '', field_name, flags=re.IGNORECASE)
        
        words = re.findall(r'[A-Z][a-z]*|[a-z]+|\d+', field_name)
        
        if not words:
            return field_name[:3]
        
        if len(words) == 1:
            return words[0][:4].lower()
        
        abbrev = ''.join(word[0].lower() for word in words)
        
        if len(abbrev) < 2:
            abbrev = field_name[:3].lower()
        
        return abbrev
    
    def estimate_compression_ratio(self, original: str, compressed: str) -> float:
        """Estimate compression ratio achieved"""
        original_tokens = self._estimate_tokens(original)
        compressed_tokens = self._estimate_tokens(compressed)
        
        if original_tokens == 0:
            return 0.0
        
        return (original_tokens - compressed_tokens) / original_tokens
    
    def _estimate_tokens(self, text: str) -> int:
        """Rough estimation of token count"""
        return len(text) // 4
    
    def get_compression_stats(self, original: str, compressed: str) -> Dict[str, any]:
        """Get detailed compression statistics"""
        original_length = len(original)
        compressed_length = len(compressed)
        original_tokens = self._estimate_tokens(original)
        compressed_tokens = self._estimate_tokens(compressed)
        
        return {
            "original_length": original_length,
            "compressed_length": compressed_length,
            "length_reduction": original_length - compressed_length,
            "length_ratio": (original_length - compressed_length) / original_length if original_length > 0 else 0,
            "original_tokens": original_tokens,
            "compressed_tokens": compressed_tokens,
            "token_reduction": original_tokens - compressed_tokens,
            "token_ratio": (original_tokens - compressed_tokens) / original_tokens if original_tokens > 0 else 0,
            "estimated_cost_savings": self._estimate_cost_savings(original_tokens, compressed_tokens)
        }
    
    def _estimate_cost_savings(self, original_tokens: int, compressed_tokens: int) -> float:
        """Estimate cost savings based on typical LLM pricing"""
        cost_per_token = 0.000002
        
        token_savings = original_tokens - compressed_tokens
        return token_savings * cost_per_token