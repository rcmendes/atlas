package example.orders;

import org.example.messaging.Listen;
import example.events.OrderPlaced;

class OrderListenerTest {
    @Listen(topics = "test")
    void onTest(OrderPlaced e) {}
}
