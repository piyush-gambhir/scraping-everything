import os
import newrelic.agent as agent


class NewRelicClientManager:
    def __init__(self):
        self.config_file_path = os.path.abspath(
            os.path.join(os.path.dirname(__file__), "..", "newrelic.ini")
        )

    def initialize(self):
        """Initialize the New Relic agent with config file"""
        agent.initialize(self.config_file_path)
        agent.register_application()

    @staticmethod
    def record_exception(exc, params=None):
        """Record an exception in New Relic"""
        if params is None:
            params = {}
        agent.record_exception(exc, params)

    @staticmethod
    def record_custom_event(event_type, params):
        """Record a custom event in New Relic"""
        agent.record_custom_event(event_type, params)

    @staticmethod
    def record_custom_metric(name, value):
        """Record a custom metric in New Relic"""
        agent.record_custom_metric(name, value)
