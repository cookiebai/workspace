import json
import unittest
from unittest.mock import Mock, patch

import queue_monitor as monitor


class TestRatePenalty(unittest.TestCase):
    def test_exact_original_cost(self):
        for drops in (0, 1, 7, 100, 12345):
            for sent in (0, 1, 93, 100000):
                rate, packets, penalty = monitor.rate_penalty(drops, sent)
                self.assertEqual(packets, drops + sent)
                self.assertEqual(penalty, drops * monitor.DROP_PENALTY_BYTES)
                self.assertGreaterEqual(rate, 0)
                self.assertLessEqual(rate, 1)

    @patch('queue_monitor.subprocess.run')
    def test_parse_sent_count(self, run):
        run.return_value = Mock(returncode=0, stdout=(
            'qdisc netem 1: dev test0 root\n'
            ' Sent 100000 bytes 100 pkt (dropped 5, overlimits 0 requeues 0)\n'
            ' backlog 1200b 1p requeues 0\n'
            'qdisc tbf 2: dev test0 parent 1:\n'
            ' Sent 100000 bytes 100 pkt (dropped 2, overlimits 0 requeues 0)\n'
            ' backlog 1200b 1p requeues 0\n'))
        self.assertEqual(monitor.read_host_qdiscs()['test0'],
                         {'backlog':1200,'dropped':5,'sent_packets':100})

    @patch('queue_monitor.r')
    @patch('queue_monitor.read_host_qdiscs')
    def test_queue_hash_unchanged(self, read, redis):
        read.return_value={'test0':{'backlog':1200,'dropped':15,'sent_packets':495}}
        redis.scan_iter.side_effect=lambda pattern: ['topo:link:A_B'] if pattern=='topo:link:*' else []
        redis.hgetall.return_value={'src':'A','local_iface':'eth1','host_iface':'test0','status':'UP'}
        with patch.dict(monitor._last_dropped, {'test0':5}, clear=True), patch.dict(monitor._last_sent, {'test0':5}, clear=True):
            monitor.collect_queues()
        calls=redis.pipeline.return_value.hset.call_args_list
        self.assertEqual(calls[0].kwargs['mapping'], {'eth1':1200+10*monitor.DROP_PENALTY_BYTES})
        loss=json.loads(calls[1].kwargs['mapping']['eth1'])
        self.assertEqual(loss['loss_rate'],.02)
        self.assertEqual(loss['sample_packets'],500)


if __name__ == '__main__':
    unittest.main()
