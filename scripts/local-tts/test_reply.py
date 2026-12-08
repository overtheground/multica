import json
from pathlib import Path
import tempfile
import unittest
from reply import has_task_context, split_text

class SplittingTest(unittest.TestCase):
    def test_preserves_entire_long_reply_including_unicode_and_whitespace(self):
        text = ('Привет! Ссылки: https://example.test/a.\n\nКод: `x = 2`. 🎙️ ' * 130) + 'Хвост'
        chunks = split_text(text)
        self.assertGreater(len(chunks), 1)
        self.assertEqual(''.join(chunks), text)
        self.assertTrue(all(0 < len(chunk) <= 1800 for chunk in chunks))

    def test_unbroken_text(self):
        text = 'я' * 5000
        self.assertEqual(''.join(split_text(text)), text)
        self.assertEqual(list(map(len, split_text(text))), [1800, 1800, 1400])

class TaskContextTest(unittest.TestCase):
    def write_env_file(self, payload):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        path = Path(directory.name) / 'task-env.json'
        path.write_text(json.dumps(payload), encoding='utf-8')
        return str(path)

    def test_task_id_in_environment(self):
        self.assertTrue(has_task_context({'MULTICA_TASK_ID': 'task-1'}))

    def test_active_env_file(self):
        path = self.write_env_file({'active': True, 'env': {'MULTICA_TASK_ID': 'task-1'}})
        self.assertTrue(has_task_context({'MULTICA_TASK_ENV_FILE': path}))

    def test_inactive_env_file(self):
        path = self.write_env_file({'active': False})
        self.assertFalse(has_task_context({'MULTICA_TASK_ENV_FILE': path}))

    def test_active_env_file_without_task_id(self):
        path = self.write_env_file({'active': True, 'env': {'MULTICA_TOKEN': 'x'}})
        self.assertFalse(has_task_context({'MULTICA_TASK_ENV_FILE': path}))

    def test_missing_or_unreadable_file(self):
        self.assertFalse(has_task_context({'MULTICA_TASK_ENV_FILE': '/nonexistent/task-env.json'}))

    def test_neither_source(self):
        self.assertFalse(has_task_context({}))


if __name__ == '__main__':
    unittest.main()
