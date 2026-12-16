package example.orders;
import org.example.messaging.Listen;
class Broken {
    @Listen(topics = "x")
    void onX(Foo f {   // syntax error
    }
}
