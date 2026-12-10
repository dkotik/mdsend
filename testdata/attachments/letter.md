---
from: Test Sender <mock@test.com>
subject: "test regular and inline attachments"
attachments: ["../../internal/testdata/image/cat_1.jpg", "attachment.txt"]
templates: ["template.html"]
---

# Test Attachments

Inline attachment here: ![cat_2.jpg](../../internal/testdata/image/cat_2.jpg)

Repeating should not fluke the test: ![cat_2.jpg](../../internal/testdata/image/cat_2.jpg)
