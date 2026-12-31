#!/usr/bin/env python3
"""Validate the UST field registry and repository contract examples/configurations."""

from pathlib import Path
import re
import sys

try:
    import yaml
except ImportError as exc:
    raise SystemExit("PyYAML is required: python -m pip install PyYAML") from exc

ROOT = Path(__file__).resolve().parents[1]
REGISTRY = ROOT / "contracts/fields/registry.yaml"
ISO_DURATION = re.compile(
    r"^P(?=\d|T)(?:\d+Y)?(?:\d+M)?(?:\d+W)?(?:\d+D)?"
    r"(?:T(?=\d)(?:\d+H)?(?:\d+M)?(?:\d+(?:\.\d+)?S)?)?$"
)


def fail(message: str) -> None:
    print(f"ERROR: {message}", file=sys.stderr)
    raise SystemExit(1)


def load_yaml(path: Path):
    try:
        return yaml.safe_load(path.read_text(encoding="utf-8"))
    except Exception as exc:
        fail(f"Invalid YAML in {path.relative_to(ROOT)}: {exc}")


registry = load_yaml(REGISTRY)
if not isinstance(registry, dict) or registry.get("version") != 1:
    fail("contracts/fields/registry.yaml must declare version: 1")

registered_files = registry.get("files")
if not isinstance(registered_files, list) or not registered_files:
    fail("Field registry must contain a non-empty files list")

field_ids = {}
for relative in registered_files:
    path = REGISTRY.parent / str(relative)
    if not path.is_file():
        fail(f"Registered field file does not exist: {path.relative_to(ROOT)}")
    document = load_yaml(path)
    fields = document.get("fields") if isinstance(document, dict) else None
    if not isinstance(fields, list):
        fail(f"{path.relative_to(ROOT)} must contain a fields list")
    for field in fields:
        if not isinstance(field, dict):
            fail(f"Invalid field entry in {path.relative_to(ROOT)}")
        required = ("id", "name", "meaning", "type", "format", "scope", "constraints", "examples")
        missing = [key for key in required if key not in field]
        if missing:
            fail(f"Field in {path.relative_to(ROOT)} missing: {', '.join(missing)}")
        field_id = field["id"]
        if not isinstance(field_id, str) or not field_id.strip():
            fail(f"Invalid field id in {path.relative_to(ROOT)}")
        if field_id in field_ids:
            fail(f"Duplicate field id '{field_id}' in {field_ids[field_id]} and {path.relative_to(ROOT)}")
        field_ids[field_id] = path.relative_to(ROOT)

duration = next((f for p in registered_files for f in load_yaml(REGISTRY.parent / str(p)).get("fields", []) if f.get("id") == "duration"), None)
if duration is None:
    fail("The current baseline registry must define duration")
if duration.get("format") != "ISO 8601 duration":
    fail("duration must use ISO 8601 duration format")
for value in duration.get("examples", []):
    if not isinstance(value, str) or not ISO_DURATION.fullmatch(value):
        fail(f"Invalid ISO 8601 duration example: {value!r}")

# Parse all repository YAML files covered by the contract/configuration standard.
yaml_paths = list((ROOT / "config/providers").rglob("*.yaml"))
yaml_paths += list((ROOT / "contracts").rglob("*.yaml"))
for path in yaml_paths:
    load_yaml(path)

# Check the public unified-contract example uses canonical duration values.
example = load_yaml(ROOT / "contracts/data.yaml")
duration_specs = []
def collect_duration_specs(value):
    if isinstance(value, dict):
        if value.get("编号") == "duration":
            duration_specs.append(value)
        for child in value.values():
            collect_duration_specs(child)
    elif isinstance(value, list):
        for child in value:
            collect_duration_specs(child)

collect_duration_specs(example)
if not duration_specs:
    fail("contracts/data.yaml must demonstrate the registered duration field")
for spec in duration_specs:
    options = spec.get("选项", [])
    if not isinstance(options, list) or not options:
        fail("duration example must contain literal options")
    for option in options:
        value = option.get("值") if isinstance(option, dict) else None
        if not isinstance(value, str) or not ISO_DURATION.fullmatch(value):
            fail(f"duration option must be an ISO 8601 string, got {value!r}")

# Provider API parameter names may remain unchanged, but public contract output must
# use the registered identifier and canonical ISO 8601 duration string.
provider_yaml = list((ROOT / "config/providers").rglob("*.yaml"))
for path in provider_yaml:
    source = path.read_text(encoding="utf-8")
    if re.search(r"编号:\\s*days\\s*\\n\\s*名称:\\s*(?:套餐天数|租用天数|续费天数|剩余天数|使用期限)", source):
        fail(f"{path.relative_to(ROOT)} exposes a duration as the non-standard field 'days'")
    if re.search(r"编号:\\s*duration(?:\\s|$)", source):
        if '"P{{' not in source and not re.search(r'值:\\s*P\\d', source):
            fail(f"{path.relative_to(ROOT)} defines duration without converting it to ISO 8601")

# Existing provider duration terms may remain in supplier inputs/intermediate responses.
# Their final composed discovery output must use the registered field identifier.
composed = list((ROOT / "config/providers").glob("*/composed_workflows/discover.yaml"))
for path in composed:
    source = path.read_text(encoding="utf-8")
    if "duration_days" in source or "term_days" in source:
        if not re.search(r"编号:\s*duration(?:\s|$)", source):
            fail(f"{path.relative_to(ROOT)} has duration data but does not output registered field 'duration'")
        if '值: "P{{option}}D"' not in source:
            fail(f"{path.relative_to(ROOT)} must convert day-based duration options to ISO 8601 (P{{option}}D)")
    if re.search(r"编号:\s*(?:duration_days|term_days)\b", source):
        fail(f"{path.relative_to(ROOT)} uses a non-standard duration field identifier")

print(f"Validated {len(field_ids)} registered field(s), {len(yaml_paths)} YAML file(s), and {len(composed)} composed discovery workflow(s).")
