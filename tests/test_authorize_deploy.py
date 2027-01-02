import importlib.util
import unittest
from pathlib import Path

spec = importlib.util.spec_from_file_location("guard", Path(__file__).resolve().parents[1] / "scripts/authorize-deploy.py")
guard = importlib.util.module_from_spec(spec)
spec.loader.exec_module(guard)
SHA = "a" * 40
BASE = dict(EVENT_NAME="workflow_dispatch", REF_TYPE="branch", REF_NAME="main", SOURCE_SHA=SHA,
            DEFAULT_BRANCH="main", INPUT_TARGET="production", INPUT_SHA=SHA, AUTHORIZED_SHA=SHA,
            EXPECTED_LIVE_BUILD="23631c9")


class ReleaseGuard(unittest.TestCase):
    def test_exact_authorized_production(self):
        self.assertEqual(guard.authorize(BASE), "production")

    def test_explicit_preview(self):
        self.assertEqual(guard.authorize(dict(BASE, INPUT_TARGET="preview", REF_NAME="review/test", AUTHORIZED_SHA="")), "preview")

    def test_push_build_only(self):
        for ref in ("main", "review/test"):
            self.assertEqual(guard.authorize(dict(BASE, EVENT_NAME="push", REF_NAME=ref, PUSH_DELETED="false", PUSH_AFTER=SHA)), "none")

    def test_rejected_events(self):
        for overrides in (
            dict(EVENT_NAME="push", PUSH_DELETED="true", PUSH_AFTER="0"*40),
            dict(EVENT_NAME="push", PUSH_DELETED="false", PUSH_AFTER="b"*40),
            dict(EVENT_NAME="pull_request"), dict(EVENT_NAME="schedule"),
            dict(REF_TYPE="tag"), dict(SOURCE_SHA="abcd"), dict(INPUT_SHA="abcd"),
            dict(REF_NAME="review/test"), dict(AUTHORIZED_SHA=""),
            dict(AUTHORIZED_SHA="b"*40), dict(EXPECTED_LIVE_BUILD=""),
            dict(INPUT_TARGET="bad"),
        ):
            with self.subTest(overrides=overrides), self.assertRaises(ValueError):
                guard.authorize(dict(BASE, **overrides))


if __name__ == "__main__":
    unittest.main()
