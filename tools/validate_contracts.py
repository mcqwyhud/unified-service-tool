#!/usr/bin/env python3
"""Validate UST output-contract examples and provider YAML syntax."""

from pathlib import Path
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
