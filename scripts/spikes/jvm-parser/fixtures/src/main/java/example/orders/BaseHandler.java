package example.orders;

import org.example.messaging.Publisher;

public abstract class BaseHandler<T> {
    protected Publisher publisher;
    protected abstract T key();
}
