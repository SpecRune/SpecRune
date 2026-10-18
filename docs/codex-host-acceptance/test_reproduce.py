"""Environment isolation regression tests; no host launch or trust changes."""
import importlib.util
import os
from pathlib import Path
import re
import sys
import unittest
from unittest.mock import patch

sys.dont_write_bytecode = True
REPO = Path(__file__).resolve().parents[2]


def load_helper(path):
    spec = importlib.util.spec_from_file_location("acceptance_helper", path)
    helper = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(helper)
    return helper


def native_env_names():
    """Follow the actual CLI tables so a newly supported host cannot leak."""
    names = {"SPECRUNE_REPO", "TRELLIS_CONTEXT_ID", "SPECRUNE_PLATFORM",
             "TRELLIS_PLATFORM", "CODEX_SESSION_ID"}
    for filename, tables in (
        ("active.go", ("envSessionKeys", "envConversationKeys", "envTranscriptKeys")),
        ("platform.go", ("platformProjectEnv",)),
    ):
        source = (REPO / "core/internal/trellis" / filename).read_text()
        for table in tables:
            block = re.search(r"var " + table + r"\b.*?\n}\n", source, re.S)
            if block is None:
                raise AssertionError("native environment table not found: " + table)
            keys = re.findall(r'"([A-Z][A-Z0-9_]+)"', block.group())
            if not keys:
                raise AssertionError("native environment table has no keys: " + table)
            names.update(keys)
    return names


class HostEnvironmentTest(unittest.TestCase):
    helper_path = REPO / "docs/codex-host-acceptance/reproduce.py"

    def test_inherited_host_identity_is_removed_without_mutating_parent(self):
        helper = load_helper(self.helper_path)
        inherited = {name: "outer-host-value" for name in native_env_names()}
        inherited.update(PATH="original-path", ACCEPTANCE_KEEP="retained")
        with patch.dict(os.environ, inherited, clear=True):
            cleaned = helper.clean_env(Path("/tmp/acceptance-fixture"))
            for name in native_env_names():
                with self.subTest(name=name):
                    self.assertNotIn(name, cleaned)
            self.assertEqual(cleaned["ACCEPTANCE_KEEP"], "retained")
            self.assertEqual(cleaned["PATH"],
                             "/tmp/acceptance-fixture/bin" + os.pathsep + "original-path")
            self.assertEqual(dict(os.environ), inherited)


class DispatchEnvironmentTest(HostEnvironmentTest):
    helper_path = REPO / "docs/codex-dispatch-consistency/reproduce.py"


if __name__ == "__main__":
    unittest.main()
