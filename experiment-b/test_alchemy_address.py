import unittest
from alchemy_address import destination


class DestinationTests(unittest.TestCase):
    def test_published_vectors(self):
        for address, script in [('1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa', '76a91462e907b15cbf27d5425399ebf6f0fb50ebb88f1888ac'), ('3J98t1WpEZ73CNmQviecrnyiWrnqRhWNLy', 'a914b472a266d0bd89c13706a4132ccfb16f7c3b9fcb87'), ('BC1QW508D6QEJXTDG4Y5R3ZARVARY0C5XW7KV8F3T4', '0014751e76e8199196d454941c45d1b3a323f1433bd6'), ('bc1p0xlxvlhemja6c4dqv22uapctqupfhlxm9h8z3k2e72q4k9hcz7vqzk5jj0', '512079be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798')]:
            self.assertEqual(destination(script), address.lower() if address.startswith('BC1') else address)

    def test_exact_key(self):
        key = '0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798'
        self.assertEqual(destination('21' + key + 'ac'), key)
        for invalid in ('', '6a', '21'+'02'+'ff'*32+'ac', '51', '51'+'21'*33):
            self.assertEqual(destination(invalid), '')
