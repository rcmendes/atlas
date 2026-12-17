package example.orders;

import example.events.OrderPlaced;
import example.events.OrderCancelled;

public sealed class OrderService extends BaseHandler<String> permits Special {
    public void place(String id) {
        publisher.send("orders", new OrderPlaced(id));
        OrderCancelled c = new OrderCancelled(id);
        publisher.send("cancels", c);
        publisher.send("raw", build());
    }
    String key() { return "k"; }
    OrderPlaced build() { return null; }
}
