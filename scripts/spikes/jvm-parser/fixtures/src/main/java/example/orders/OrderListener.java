package example.orders;

import java.util.List;
import org.example.messaging.Listen;
import org.example.messaging.Record;
import example.events.OrderPlaced;
import example.events.*;

public class OrderListener extends BaseHandler<String> {

    @Listen(topics = {"orders", "orders-retry"}, group = "order-group")
    public void onPlaced(OrderPlaced event) {
        var local = switch (event.kind()) {
            case "a" -> 1;
            default -> 2;
        };
        Runnable r = () -> System.out.println(local);
        r.run();
    }

    @Listen(topics = "refunds")
    void onRefund(Record<String, RefundIssued> record, int partition) {
        String block = """
            text block with "quotes"
            """;
    }

    @Listen(topics = "shipping")
    public void onShipped(List<ShipmentSent> batch) {}

    @Listen(topics = "unknown")
    public void onUnknown(Mystery m) {}

    @Deprecated
    public void notAListener(OrderPlaced e) {}

    record Inner(int id) {}

    static class Nested {
        @Listen(topics = "nested")
        void onNested(NestedEvent e) {}
    }
}
