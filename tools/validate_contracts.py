#!/usr/bin/env python3
"""Validate UST output-contract examples and provider YAML syntax."""

from pathlib import Path
import re
import sys

try:
    import yaml
except ImportError as exc:
    raise SystemExit("PyYAML is required: python -m pip install PyYAML") from exc

ROOT = Path(__file__).resolve().parents[1]


def fail(message: str) -> None:
    print(f"ERROR: {message}", file=sys.stderr)
    raise SystemExit(1)


def load_yaml(path: Path):
    try:
        return yaml.safe_load(path.read_text(encoding="utf-8"))
    except Exception as exc:
        fail(f"Invalid YAML in {path.relative_to(ROOT)}: {exc}")


yaml_paths = list((ROOT / "config/providers").rglob("*.yaml"))
yaml_paths += list((ROOT / "contracts").rglob("*.yaml"))
for path in yaml_paths:
    load_yaml(path)

example_path = ROOT / "contracts/data.yaml"
example = load_yaml(example_path)
if not isinstance(example, dict) or not isinstance(example.get("data"), list):
    fail("contracts/data.yaml must define the root data collection array")

for collection_index, collection in enumerate(example["data"]):
    if not isinstance(collection, dict):
        fail(f"contracts/data.yaml data[{collection_index}] must be an object")
    specs = collection.get("规格定义", [])
    columns = collection.get("数据列定义", [])
    rows = collection.get("数据")
    if not isinstance(specs, list) or not isinstance(columns, list):
        fail(f"data[{collection_index}] specifications and columns must be arrays")
    if not isinstance(rows, list):
        fail(f"data[{collection_index}] 数据 must be an array")
    for spec_index, spec in enumerate(specs):
        if not isinstance(spec, dict):
            fail(f"data[{collection_index}].规格定义[{spec_index}] must be an object")
        semantic = spec.get("语义")
        if semantic is None:
            options_without_semantics = spec.get("选项", [])
            if isinstance(options_without_semantics, list) and any(
                isinstance(option, dict) and "语义值" in option for option in options_without_semantics
            ):
                fail(f"data[{collection_index}].规格定义[{spec_index}] has 语义值 without 语义 metadata")
        if semantic is not None:
            if not isinstance(semantic, dict) or not isinstance(semantic.get("编号"), str) or not semantic["编号"].strip():
                fail(f"data[{collection_index}].规格定义[{spec_index}] has invalid 语义.编号")
            for key in ("格式", "单位"):
                if key in semantic and not isinstance(semantic[key], str):
                    fail(f"data[{collection_index}].规格定义[{spec_index}].语义.{key} must be a string")
            options = spec.get("选项", [])
            if not isinstance(options, list):
                fail(f"data[{collection_index}].规格定义[{spec_index}].选项 must be an array")
            for option_index, option in enumerate(options):
                if not isinstance(option, dict):
                    fail(f"data[{collection_index}].规格定义[{spec_index}].选项[{option_index}] must be an object")
                if "语义值" not in option:
                    continue
                normalized = option["语义值"]
                if normalized is None or isinstance(normalized, (dict, list)):
                    fail(f"data[{collection_index}].规格定义[{spec_index}].选项[{option_index}].语义值 must be a non-null scalar")
                if semantic["编号"] == "duration" and semantic.get("格式") == "iso8601":
                    if not isinstance(normalized, str) or not re.fullmatch(
                        r"P(?=\d|T)(?:\d+Y)?(?:\d+M)?(?:\d+W)?(?:\d+D)?"
                        r"(?:T(?=\d)(?:\d+H)?(?:\d+M)?(?:\d+(?:\.\d+)?S)?)?",
                        normalized,
                    ):
                        fail(f"data[{collection_index}].规格定义[{spec_index}].选项[{option_index}] has invalid ISO 8601 Duration semantic value")

    expected_width = len(specs) + len(columns)
    for row_index, row in enumerate(rows):
        if not isinstance(row, list):
            fail(f"data[{collection_index}].数据[{row_index}] must be a sparse array row")
        if len(row) != expected_width:
            fail(
                f"data[{collection_index}].数据[{row_index}] has {len(row)} values; "
                f"expected {expected_width} (spec dimensions + data columns)"
            )

print(
    f"Validated unified output-contract sparse arrays "
    f"({len(example['data'])} collections) and {len(yaml_paths)} YAML file(s)."
)
